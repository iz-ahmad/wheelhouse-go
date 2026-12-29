package wheelhouse_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type formProducts struct{ resource.Base[testapp.Product] }

func (formProducts) Form() layout.Node {
	return layout.Stack(
		layout.Section("Details", layout.Grid(2,
			field.Text("name").Required().Max(20),
			field.BelongsTo("category"),
			field.Money("price").Currency("EUR", "JPY"),
			field.Number("stock").Min(0).Default(1),
		)),
		field.Textarea("description").Help("Shown to buyers").VisibleWhen(cond.Eq("status", testapp.Live)),
		layout.Side(
			field.Select("status").Default(testapp.Draft).Labels(map[any]string{testapp.Live: "On sale"}),
			field.Toggle("active"),
		),
	)
}

type codes struct{ resource.Base[testapp.Code] }

// panelOf is a signed-in client of a panel with the resources.
func panelOf(t *testing.T, resources []resource.Resource, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = resources
	}), with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value"}
	remember := "remember-token-value"
	user.RememberToken = &remember
	seed(t, client, &user)

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
}

func shop(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return panelOf(t, []resource.Resource{formProducts{}, teamCategories{}, resource.Of[testapp.User]()}, with...)
}

const products = "/admin/api/v1/resources/products"

// signedInKey is the key of the signed-in user.
func signedInKey(t *testing.T, client *laraveltest.Client) string {
	t.Helper()

	user, err := model.Query[testapp.User]().WhereEq("email", "ana@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return strconv.FormatInt(user.ID, 10)
}

func input(name string) map[string]any {
	return map[string]any{"name": name, "status": "draft", "price": "9.95", "price_currency": "EUR", "stock": "2", "active": true}
}

func TestCreateEditDeleteOverTheAPI(t *testing.T) {
	t.Parallel()

	client := shop(t)
	tools := testapp.Category{TeamID: 1, Name: "Tools"}
	seed(t, client, &tools)
	toolsKey := strconv.FormatInt(tools.ID, 10)

	form := get[api.Form](t, client, "/resources/products/form")
	var names []string
	for _, f := range form.Fields {
		names = append(names, f.Name+":"+f.Kind)
	}
	want := []string{"name:text", "category:belongs_to", "price:money", "stock:number", "description:textarea", "status:select", "active:toggle"}
	if !slices.Equal(names, want) || form.Singular != "Product" || !form.Drafts {
		t.Errorf("form: got %v, %+v", names, form)
	}
	price, stock, status := form.Fields[2], form.Fields[3], form.Fields[5]
	if !slices.Equal(price.Currencies, []api.Currency{{Code: "EUR", Decimals: 2}, {Code: "JPY", Decimals: 0}}) ||
		stock.Min == nil || *stock.Min != 0 || stock.Default == nil || *stock.Default != "1" ||
		status.Default == nil || *status.Default != "draft" ||
		!slices.Equal(status.Options, []api.Choice{{Value: "draft", Label: "Draft"}, {Value: "live", Label: "On sale"}, {Value: "out_of_stock", Label: "Out of stock"}}) {
		t.Errorf("fields: got %+v", form.Fields)
	}
	if when := form.Fields[4].VisibleWhen; when == nil || when.Op != "eq" || when.Field != "status" || !slices.Equal(when.Texts, []string{"live"}) {
		t.Errorf("condition: got %+v", when)
	}
	if root := form.Layout; root.Kind != "stack" || root.Children[0].Title != "Details" || root.Children[0].Children[0].Children[0].Field != "name" {
		t.Errorf("layout: got %+v", root)
	}

	list := get[api.Resource](t, client, "/resources/products")
	if list.Singular != "Product" || !list.CanCreate || !list.CanView {
		t.Errorf("resource: got %+v", list)
	}
	if me := get[api.Meta](t, client, "/meta").User; me.ID != signedInKey(t, client) {
		t.Errorf("user: got %+v", me)
	}

	res := client.PostJSON(products+"/records", input("Saw"))
	res.AssertStatus(http.StatusCreated)
	path := products + "/records/" + decode[api.Created](t, res).Key

	res = client.GetJSON(path)
	res.AssertOK()
	record := decode[api.RecordDetail](t, res)
	if record.Title != "Saw" || !record.CanUpdate || !record.CanDelete || len(record.Version) != 64 ||
		record.Values["price"].Value == nil || *record.Values["price"].Value != "9.95" || record.Values["category"].Value != nil {
		t.Errorf("record: got %s", res.Body)
	}

	body := input("Axe")
	body["_version"], body["category"] = record.Version, toolsKey
	res = client.PutJSON(path, body)
	res.AssertOK()
	if got := decode[api.RecordDetail](t, res); got.Title != "Axe" || got.Values["category"].Label != "Tools" || got.Version == record.Version {
		t.Errorf("updated: got %s", res.Body)
	}

	res = client.PutJSON(path, body)
	res.AssertStatus(http.StatusConflict)
	if got := decode[api.Conflict](t, res); got.Message != "This record was changed after you opened it." || got.Current.Title != "Axe" {
		t.Errorf("stale: got %s", res.Body)
	}

	options := get[api.Options](t, client, "/resources/products/options/category?search=too")
	if !slices.Equal(options.Options, []api.Choice{{Value: toolsKey, Label: "Tools"}}) || options.More {
		t.Errorf("options: got %+v", options)
	}
	client.GetJSON(products + "/options/category?search=" + strings.Repeat("a", 101)).AssertStatus(http.StatusUnprocessableEntity)

	client.DeleteJSON(path).AssertStatus(http.StatusNoContent)
	client.GetJSON(path).AssertNotFound()
}

func TestAFormsTextIsTranslated(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Translations = fstest.MapFS{"es.json": {Data: []byte(
			`{"Product":"Artículo","Details":"Detalles","Name":"Nombre","Shown to buyers":"Visible al comprador","On sale":"En venta","Draft":"Borrador"}`)}}
	})
	client := shop(t, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "es"}))

	form := get[api.Form](t, client, "/resources/products/form")

	if form.Singular != "Artículo" || form.Layout.Children[0].Title != "Detalles" || form.Fields[0].Label != "Nombre" ||
		form.Fields[4].Help != "Visible al comprador" || form.Fields[5].Options[0].Label != "Borrador" || form.Fields[5].Options[1].Label != "En venta" {
		t.Errorf("got %+v", form)
	}
}

func TestLiveValidationAnswers(t *testing.T) {
	t.Parallel()

	client := shop(t)
	live := client.WithPrecognition()

	live.PostJSON(products+"/records", input("Saw")).AssertStatus(http.StatusNoContent)
	bad := input(strings.Repeat("a", 21))
	bad["stock"] = "-1"
	res := live.WithHeader("Precognition-Validate-Only", "name").PostJSON(products+"/records", bad)
	res.AssertStatus(http.StatusUnprocessableEntity)
	if got := decode[api.ErrorBody](t, res).Errors; len(got) != 1 || len(got["name"]) != 1 {
		t.Errorf("got %s", res.Body)
	}
	if n, err := model.Query[testapp.Product]().Count(client.Context()); err != nil || n != 0 {
		t.Errorf("stored %d, %v", n, err)
	}
}

func TestWritesNeedTheSameSite(t *testing.T) {
	t.Parallel()

	client := shop(t)
	product := goods("Saw")
	seed(t, client, product)
	other := client.WithHeader("Sec-Fetch-Site", "cross-site")
	path := products + "/records/" + strconv.FormatInt(product.ID, 10)

	for name, res := range map[string]*webtest.Response{
		"create": other.PostJSON(products+"/records", input("Axe")),
		"update": other.PutJSON(path, input("Axe")),
		"delete": other.DeleteJSON(path),
	} {
		if res.Status != http.StatusForbidden || res.Header.Get("X-CSRF-Error") != "token-mismatch" {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
	}
	if n, err := model.Query[testapp.Product]().Count(client.Context()); err != nil || n != 1 {
		t.Errorf("got %d records, %v", n, err)
	}
}

type pagedUsers struct{ resource.Base[testapp.User] }

func (pagedUsers) Detail() layout.Node {
	return layout.Stack(column.Text("name"), column.Text("email"))
}

func TestNoRecordResponseHoldsASecret(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{pagedProducts{}, teamCategories{}, pagedUsers{}})
	token := "api-token-value"
	product := goods("Saw")
	product.APIToken, product.CostNote = &token, "cost-note-value"
	seed(t, client, product)

	answers := map[string]*webtest.Response{}
	for slug, key := range map[string]string{"products": strconv.FormatInt(product.ID, 10), "users": signedInKey(t, client)} {
		base := "/admin/api/v1/resources/" + slug
		answers[slug+" form"] = client.GetJSON(base + "/form")
		answers[slug+" detail"] = client.GetJSON(base + "/detail")
		answers[slug+" record"] = client.GetJSON(base + "/records/" + key)
		stale := input("Saw")
		stale["email"], stale["is_admin"], stale["_version"] = "ana@example.com", false, strings.Repeat("0", 64)
		answers[slug+" stale"] = client.PutJSON(base+"/records/"+key, stale)
		answers[slug+" invalid"] = client.PutJSON(base+"/records/"+key, map[string]any{"name": []any{"x"}})
	}

	for name, res := range answers {
		status := map[string]int{"stale": http.StatusConflict, "invalid": http.StatusUnprocessableEntity}[strings.Fields(name)[1]]
		if status == 0 {
			status = http.StatusOK
		}
		if res.Status != status {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
		for _, secret := range []string{"hashed-password-value", "remember-token-value", token, "cost-note-value", "password", "api_token", "cost_note"} {
			if strings.Contains(res.Body, secret) {
				t.Errorf("%s holds %q: %s", name, secret, res.Body)
			}
		}
	}
}

func TestAKeyMayHoldASlash(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{codes{}})
	seed(t, client, &testapp.Code{ID: "a/b c", Name: "first"})
	path := "/admin/api/v1/resources/codes/records/" + url.PathEscape("a/b c")

	res := client.GetJSON(path)
	res.AssertOK()
	record := decode[api.RecordDetail](t, res)
	if record.Key != "a/b c" {
		t.Errorf("got %s", res.Body)
	}
	client.PutJSON(path, map[string]any{"name": "second", "_version": record.Version}).AssertOK()
	client.DeleteJSON(path).AssertStatus(http.StatusNoContent)
}

func TestAResourceThatCantCreateSaysSo(t *testing.T) {
	t.Parallel()

	client := shop(t)

	if got := get[api.Resource](t, client, "/resources/categories"); got.CanCreate || got.CanView {
		t.Errorf("got %+v", got)
	}
	client.PostJSON("/admin/api/v1/resources/categories/records", map[string]any{"name": "x"}).AssertForbidden()
}

func TestABodyThatIsNoObjectIsRefused(t *testing.T) {
	t.Parallel()

	client := shop(t)
	product := goods("Saw")
	seed(t, client, product)
	key := strconv.FormatInt(product.ID, 10)
	record := get[api.RecordDetail](t, client, "/resources/products/records/"+key)

	for name, tt := range map[string]struct {
		body any
		// The framework refuses a body that isn't an object before the panel.
		status int
	}{
		"a list":        {[]any{}, http.StatusBadRequest},
		"text":          {"x", http.StatusBadRequest},
		"a number":      {5, http.StatusBadRequest},
		"nested values": {map[string]any{"name": map[string]any{"a": "b"}, "stock": []any{1}, "_version": record.Version}, http.StatusUnprocessableEntity},
		"nothing":       {map[string]any{}, http.StatusUnprocessableEntity},
	} {
		for method, res := range map[string]*webtest.Response{
			"create": client.PostJSON(products+"/records", tt.body),
			"update": client.PutJSON(products+"/records/"+key, tt.body),
		} {
			if res.Status != tt.status {
				t.Errorf("%s %s: got %d %s", method, name, res.Status, res.Body)
			}
		}
	}
}

func TestTheFormSaysWhichAmountsTakeACurrency(t *testing.T) {
	t.Parallel()

	form := get[api.Form](t, shop(t), "/resources/products/form")

	for _, f := range form.Fields {
		want := ""
		if f.Name == "price" {
			want = "price_currency"
		}
		if f.CurrencyInput != want {
			t.Errorf("%s: got currency input %q, want %q", f.Name, f.CurrencyInput, want)
		}
	}
}

// The interface sends every value as text.
func TestValuesArriveAsText(t *testing.T) {
	t.Parallel()

	client := shop(t)
	for _, active := range []string{"true", "false"} {
		body := map[string]any{"name": "Text " + active, "status": "draft", "price": "9.95", "price_currency": "EUR", "stock": "2", "active": active}

		created := client.PostJSON(products+"/records", body)

		if created.Status != http.StatusCreated {
			t.Fatalf("%s: got %d %s", active, created.Status, created.Body)
		}
		var key api.Created
		if err := json.Unmarshal([]byte(created.Body), &key); err != nil {
			t.Fatal(err)
		}
		record := get[api.RecordDetail](t, client, "/resources/products/records/"+key.Key)
		if got := record.Values["active"].Value; got == nil || *got != active {
			t.Errorf("%s: saved %v", active, got)
		}
	}
}

type pagedProducts struct{ formProducts }

func (pagedProducts) Detail() layout.Node {
	return layout.Stack(
		layout.Section("Details", column.Text("name").Editable(), column.Money("price"), column.Text("category.name").Label("Category")),
		layout.Side(column.Badge("status").Editable()),
	)
}

func TestADetailPageOverTheAPI(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{pagedProducts{}, teamCategories{}, resource.Of[testapp.User]()})

	described := client.GetJSON(products)
	var list api.Resource
	if err := json.Unmarshal([]byte(described.Body), &list); err != nil || !list.Detail {
		t.Fatalf("got %d %s %v", described.Status, described.Body, err)
	}

	res := client.GetJSON(products + "/detail")
	var page api.Detail
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil || res.Status != http.StatusOK {
		t.Fatalf("got %d %s %v", res.Status, res.Body, err)
	}
	var columns []string
	for _, c := range page.Columns {
		columns = append(columns, c.Name+" "+c.Label+" "+c.Kind+" "+c.Edits)
	}
	want := []string{"name Name text name", "price Price money ", "category.name Category text ", "status Status badge status"}
	if page.Singular != "Product" || !slices.Equal(columns, want) {
		t.Errorf("got %q %q", page.Singular, columns)
	}
	layout := page.Layout
	if layout.Kind != "stack" || len(layout.Children) != 2 || layout.Children[0].Title != "Details" ||
		layout.Children[0].Children[0].Kind != "column" || layout.Children[0].Children[0].Column != "name" ||
		layout.Children[1].Kind != "side" || layout.Children[1].Children[0].Column != "status" {
		t.Errorf("got %+v", layout)
	}

	body := input("Saw")
	body["status"] = "live"
	created := client.PostJSON(products+"/records", body)
	var made api.Created
	if err := json.Unmarshal([]byte(created.Body), &made); err != nil || created.Status != http.StatusCreated {
		t.Fatalf("got %d %s %v", created.Status, created.Body, err)
	}
	read := client.GetJSON(products + "/records/" + made.Key)
	var record api.RecordDetail
	if err := json.Unmarshal([]byte(read.Body), &record); err != nil {
		t.Fatal(err)
	}
	if cell := record.Cells["status"]; cell.Label != "On sale" && cell.Label != "Live" || *record.Cells["name"].Value != "Saw" {
		t.Errorf("got %s", read.Body)
	}
}

func TestAResourceWithoutADetailHasNoPageToReadOn(t *testing.T) {
	t.Parallel()

	client := shop(t)

	if res := client.GetJSON(products); !strings.Contains(res.Body, `"detail":false`) {
		t.Errorf("got %s", res.Body)
	}
	if res := client.GetJSON(products + "/detail"); res.Status != http.StatusNotFound {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
	created := client.PostJSON(products+"/records", input("Saw"))
	var made api.Created
	if err := json.Unmarshal([]byte(created.Body), &made); err != nil || created.Status != http.StatusCreated {
		t.Fatalf("got %d %s %v", created.Status, created.Body, err)
	}
	if res := client.GetJSON(products + "/records/" + made.Key); res.Status != http.StatusOK || strings.Contains(res.Body, `"cells"`) {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}
