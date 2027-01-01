package wheelhouse_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type shopProducts struct{ resource.Base[testapp.Product] }

func (shopProducts) Detail() layout.Node {
	return layout.Stack(column.Text("name"), column.Money("price"), column.Text("category.name"))
}

func (shopProducts) Meta() resource.Meta {
	return resource.Meta{Group: "Shop", Icon: "package", Count: true}
}

type teamCategories struct {
	resource.Base[testapp.Category]
}

func (teamCategories) Meta() resource.Meta { return resource.Meta{Count: true} }

func (teamCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{
		ViewAny: everyone,
		Scope: func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereEq("team_id", 1)
		},
	}
}

func everyone() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return nil }
}

type refusedTags struct{ resource.Base[testapp.Tag] }

func (refusedTags) Meta() resource.Meta { return resource.Meta{Count: true} }

func (refusedTags) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{AllRecords: true}
}

type secretProfiles struct{ resource.Base[testapp.Profile] }

func (secretProfiles) Meta() resource.Meta { return resource.Meta{Count: true} }

func (secretProfiles) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Profile]{
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.DenyAsNotFound() }
		},
		AllRecords: true,
	}
}

type helpedUsers struct{ resource.Base[testapp.User] }

func (helpedUsers) Detail() layout.Node {
	return layout.Stack(column.Text("name"), column.Text("email"))
}

func (helpedUsers) Table() []column.Column {
	return []column.Column{column.Text("name").Help("The full name"), column.Text("email").Searchable()}
}

type shownProducts struct{ resource.Base[testapp.Product] }

func (shownProducts) Table() []column.Column {
	written := func(context.Context, any) string { return "written" }

	return []column.Column{
		column.Money("price").Display(written),
		column.DateTime("created_at").Since().Display(written),
		column.Badge("status").Labels(map[any]string{testapp.Status("Paid"): "Paid"}),
		column.Badge("description"),
	}
}

func shown(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{shownProducts{}}
	}), with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value"}
	seed(t, client, &user)

	return client.ActingAs(&user)
}

func TestADisplayedColumnIsDescribedAsText(t *testing.T) {
	t.Parallel()

	for _, c := range get[api.Resource](t, shown(t), "/resources/products").Columns[:2] {
		if c.Kind != "text" || c.Since {
			t.Errorf("got %+v", c)
		}
	}
}

func TestABadgeValueReadsAsWords(t *testing.T) {
	t.Parallel()

	client := shown(t)
	for _, status := range []testapp.Status{"live", "out_of_stock", "EUR"} {
		product := goods(string(status))
		product.Status = status
		seed(t, client, product)
	}

	var got []string
	for _, row := range get[api.Records](t, client, "/resources/products/records").Data {
		got = append(got, row.Cells["status"].Label)
	}

	if !slices.Equal(got, []string{"EUR", "Out of stock", "Live"}) {
		t.Errorf("got %v", got)
	}
}

func TestALongBadgeIsCut(t *testing.T) {
	t.Parallel()

	client := shown(t)
	long := goods("Saw")
	text := strings.Repeat("very_", 100) + "long"
	long.Description = &text
	seed(t, client, long)

	got := get[api.Records](t, client, "/resources/products/records").Data[0].Cells["description"]

	if n := len([]rune(got.Label)); n > 301 || len([]rune(*got.Value)) > 301 {
		t.Errorf("got a label of %d", n)
	}
}

func TestAWrittenLabelIsTranslatedAndDataIsNot(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"es.json": {Data: []byte(`{"Paid":"Pagado","Draft":"Borrador"}`)}}
	})
	client := shown(t, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "es"}))
	paid, draft := goods("Saw"), goods("Axe")
	paid.Status, draft.Status = "Paid", "Draft"
	seed(t, client, draft, paid)

	rows := get[api.Records](t, client, "/resources/products/records").Data

	if got := rows[0].Cells["status"].Label; got != "Pagado" {
		t.Errorf("a written label: got %q", got)
	}
	if got := rows[1].Cells["status"].Label; got != "Draft" {
		t.Errorf("a value from the database: got %q", got)
	}
}

func store(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return storeWith(t, func(*settings) {}, with...)
}

func storeWith(t *testing.T, configure func(*settings), with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{shopProducts{}, teamCategories{}, refusedTags{}, secretProfiles{}, helpedUsers{}}
		configure(cfg)
	}), with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value"}
	remember := "remember-token-value"
	user.RememberToken = &remember
	seed(t, client, &user)

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
}

func seed[T any](t testing.TB, client *laraveltest.Client, records ...*T) {
	t.Helper()

	for _, record := range records {
		if err := model.Create(client.Context(), record); err != nil {
			t.Fatal(err)
		}
	}
}

func goods(name string) *testapp.Product {
	return &testapp.Product{Name: name, Status: testapp.OutOfStock, Price: testapp.Money{Amount: 1999, Currency: "EUR"}}
}

// get decodes a successful answer.
func get[T any](t *testing.T, client *laraveltest.Client, path string) T {
	t.Helper()

	res := client.GetJSON("/admin/api/v1" + path)
	res.AssertOK()

	return decode[T](t, res)
}

func decode[T any](t testing.TB, res *webtest.Response) T {
	t.Helper()

	var out T
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("%v: %s", err, res.Body)
	}

	return out
}

func TestMetaNamesTheUserAndTheMenu(t *testing.T) {
	t.Parallel()

	client := store(t)
	got := get[api.Meta](t, client, "/meta")

	// None of the three can create: a column has no value, or the policy has no Create.
	none := []api.Action{}
	want := []api.NavigationItem{
		{Slug: "products", Label: "Products", Icon: "package", Group: "Shop", Count: true, Singular: "Product", Actions: none},
		{Slug: "categories", Label: "Categories", Icon: "folder", Count: true, Singular: "Category", Actions: none},
		{Slug: "users", Label: "Users", Icon: "users", Singular: "User", Actions: none},
	}
	if !reflect.DeepEqual(got.Navigation, want) {
		t.Errorf("got menu %+v", got.Navigation)
	}
	if got.User != (api.User{ID: signedInKey(t, client), Name: "Ana", Email: "ana@example.com"}) {
		t.Errorf("got user %+v", got.User)
	}
	if got.Preferences != (api.Preferences{Theme: "system", Sidebar: "open", Shortcuts: "on"}) {
		t.Errorf("got preferences %+v", got.Preferences)
	}
}

func TestAResourceDescribesItsList(t *testing.T) {
	t.Parallel()

	client := store(t)
	got := get[api.Resource](t, client, "/resources/users")

	want := []api.Column{
		{Name: "name", Label: "Name", Kind: "text", Help: "The full name", Totals: []string{}},
		{Name: "email", Label: "Email", Kind: "text", Totals: []string{}},
	}
	if got.Slug != "users" || got.Label != "Users" || !got.Searchable || got.Sort != "-id" ||
		!slices.Equal(got.PerPage, []int{10, 25, 50, 100}) || !reflect.DeepEqual(got.Columns, want) {
		t.Errorf("got %+v", got)
	}
	if products := get[api.Resource](t, client, "/resources/products"); !products.Columns[0].Sortable {
		t.Errorf("got %+v", products.Columns[0])
	}
}

func TestRecordsAreSentAsCells(t *testing.T) {
	t.Parallel()

	client := store(t)
	seed(t, client, goods("Saw"))

	got := get[api.Records](t, client, "/resources/products/records?sort=name&per_page=10&search=sa")

	if len(got.Data) != 1 || got.Page != 1 || got.PerPage != 10 || got.Total == nil || *got.Total != 1 || got.HasMore || got.Sort != "name" {
		t.Fatalf("got %+v", got)
	}
	cells := got.Data[0].Cells
	if got.Data[0].Key == "" || *cells["name"].Value != "Saw" || *cells["price"].Value != "1999" || cells["price"].Currency != "EUR" ||
		cells["status"].Label != "Out of stock" || cells["category.name"].Value != nil {
		t.Errorf("got %+v", cells)
	}
}

func TestARefusedResourceIsAbsentAndClosed(t *testing.T) {
	t.Parallel()

	client := store(t)

	for _, item := range get[api.Meta](t, client, "/meta").Navigation {
		if item.Slug == "tags" || item.Slug == "profiles" {
			t.Errorf("the menu shows %s", item.Slug)
		}
	}
	for slug := range get[api.Counts](t, client, "/counts").Counts {
		if slug == "tags" || slug == "profiles" {
			t.Errorf("the counts hold %s", slug)
		}
	}
	for path, status := range map[string]int{
		"/resources/tags": http.StatusForbidden, "/resources/tags/records": http.StatusForbidden,
		"/resources/profiles": http.StatusNotFound, "/resources/profiles/records": http.StatusNotFound,
		"/resources/nothing": http.StatusNotFound, "/resources/nothing/records": http.StatusNotFound,
		"/resources/Products": http.StatusNotFound,
	} {
		client.GetJSON("/admin/api/v1" + path).AssertStatus(status)
	}
}

func TestRecordsOutsideTheScopeDontExist(t *testing.T) {
	t.Parallel()

	client := store(t)
	seed(t, client, &testapp.Category{TeamID: 1, Name: "Mine"}, &testapp.Category{TeamID: 2, Name: "Theirs"})

	for path, total := range map[string]int{"/resources/categories/records": 1, "/resources/categories/records?search=theirs": 0} {
		res := client.GetJSON("/admin/api/v1" + path)
		res.AssertOK()
		got := decode[api.Records](t, res)
		if strings.Contains(res.Body, "Theirs") || got.Total == nil || *got.Total != total || len(got.Data) != total {
			t.Errorf("%s: got %s", path, res.Body)
		}
	}
	if got := get[api.Counts](t, client, "/counts").Counts; got["categories"] != (api.Counted{Count: 1}) || got["products"] != (api.Counted{}) || len(got) != 2 {
		t.Errorf("got counts %v", got)
	}
}

func TestAnOldLinkStillOpens(t *testing.T) {
	t.Parallel()

	client := store(t)
	seed(t, client, goods("a"), goods("b"), goods("c"))

	got := get[api.Records](t, client, "/resources/products/records?sort=gone&per_page=7&page=99")

	if got.Sort != "-created_at" || got.PerPage != 25 || got.Page != 99 || got.Data == nil || len(got.Data) != 0 || got.Total == nil || *got.Total != 3 {
		t.Errorf("got %+v", got)
	}
	for _, page := range []string{"", "0", "-4", "abc", "1.5", "99999999999999999999"} {
		if got := get[api.Records](t, client, "/resources/products/records?page="+page); got.Page != 1 || len(got.Data) != 3 {
			t.Errorf("page %q: got page %d with %d records", page, got.Page, len(got.Data))
		}
	}
}

func TestALongSearchIsRefused(t *testing.T) {
	t.Parallel()

	client := store(t)

	client.GetJSON("/admin/api/v1/resources/products/records?search=" + strings.Repeat("a", 100)).AssertOK()
	res := client.GetJSON("/admin/api/v1/resources/products/records?search=" + strings.Repeat("a", 101))
	res.AssertStatus(http.StatusUnprocessableEntity)
	if body := decode[api.ErrorBody](t, res); len(body.Errors["search"]) != 1 {
		t.Errorf("got %s", res.Body)
	}
}

func TestNoResponseHoldsASecret(t *testing.T) {
	t.Parallel()

	client := storeWith(t, func(cfg *settings) { cfg.Exports = wheelhouse.Exports{Direct: 1, Queue: true} }, laraveltest.FakeDisk())
	token := "api-token-value"
	product := goods("Saw")
	product.APIToken, product.CostNote = &token, "cost-note-value"
	seed(t, client, product, goods("Drill"))
	seed(t, client, &testapp.User{Name: "Bo", Email: "bo@example.com", Password: "hashed-password-value"})
	// A queued export of each, so that the endpoints of exports have one to read.
	queued := queuetest.New(client)
	exported := map[string]string{}
	for _, slug := range []string{"products", "users"} {
		asked := decode[api.Export](t, client.PostJSON("/admin/api/v1/resources/"+slug+"/export", asCSV).AssertStatus(http.StatusAccepted))
		exported[slug] = strconv.FormatInt(asked.ID, 10)
		jobs := queued.Pushed[exports.Run]()
		client.Attempt(jobs[len(jobs)-1].Job).AssertSucceeded()
	}

	// And a run of each, whose kept request holds what no answer may.
	ana := get[api.Meta](t, client, "/meta").User.ID
	for _, slug := range []string{"products", "users"} {
		if _, err := saved.AddRun(client.Context(), ana, saved.Run{
			Resource: slug, Action: "delete", Locale: "en", State: saved.RunWaiting, Total: 1,
			Asked: `{"search":"api-token-value"}`, Input: `{"note":"cost-note-value"}`,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got := get[api.Runs](t, client, "/runs").Runs; len(got) != 2 {
		t.Fatalf("got %+v", got)
	}

	for _, op := range api.Operations() {
		// TestNoRecordResponseHoldsASecret asks about one record.
		// TestNoActionAnswerHoldsASecret asks about actions.
		if op.Method != http.MethodGet || strings.Contains(op.Path, "{key}") || strings.Contains(op.Path, "{field}") || strings.Contains(op.Path, "{filter}") || strings.Contains(op.Path, "{action}") {
			continue
		}
		for _, slug := range []string{"products", "users"} {
			res := client.GetJSON("/admin/api/v1" + strings.NewReplacer("{resource}", slug, "{export}", exported[slug]).Replace(op.Path))
			res.AssertOK()
			for _, secret := range []string{"hashed-password-value", "remember-token-value", token, "cost-note-value", "password", "api_token"} {
				if strings.Contains(res.Body, secret) {
					t.Errorf("%s holds %q: %s", op.ID, secret, res.Body)
				}
			}
		}
	}
}

func TestLabelsAreTranslated(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"pt_BR.json": {Data: []byte(
			`{"Products":"Produtos","Shop":"Loja","Name":"Nome","The full name":"O nome completo","Out of stock":"Esgotado"}`)}}
	})
	client := store(t, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "pt_BR"}))
	seed(t, client, goods("Saw"))

	if got := get[api.Meta](t, client, "/meta").Navigation[0]; got.Label != "Produtos" || got.Group != "Loja" {
		t.Errorf("got %+v", got)
	}
	users := get[api.Resource](t, client, "/resources/users")
	if users.Columns[0].Label != "Nome" || users.Columns[0].Help != "O nome completo" {
		t.Errorf("got %+v", users.Columns[0])
	}
	if got := get[api.Resource](t, client, "/resources/products"); got.Label != "Produtos" {
		t.Errorf("got %q", got.Label)
	}
	if got := get[api.Records](t, client, "/resources/products/records").Data[0].Cells["status"]; got.Label != "Esgotado" || *got.Value != "out_of_stock" {
		t.Errorf("got %+v", got)
	}
}

func TestPagesAreCounted(t *testing.T) {
	t.Parallel()

	client := store(t)
	for i := range 11 {
		seed(t, client, goods(strconv.Itoa(i)))
	}

	got := get[api.Records](t, client, "/resources/products/records?per_page=10&page=2")

	if len(got.Data) != 1 || got.HasMore || *got.Total != 11 {
		t.Errorf("got %+v", got)
	}
}

type storedInCents struct{ resource.Base[testapp.Product] }

func (storedInCents) Table() []column.Column {
	return []column.Column{column.Money("price").Cents()}
}

func TestACentsAmountSaysItsDecimals(t *testing.T) {
	t.Parallel()

	client := signedIn(t, serve(t, func(cfg *settings) {
		open(cfg)
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{storedInCents{}}
	}), true)
	seed(t, client, goods("Saw"))

	got := get[api.Records](t, client, "/resources/products/records").Data[0].Cells["price"]

	if got.Decimals == nil || *got.Decimals != 2 {
		t.Errorf("got %+v", got)
	}
}
