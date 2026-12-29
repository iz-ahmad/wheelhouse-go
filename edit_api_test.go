package wheelhouse_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type editableProducts struct{ formProducts }

func (editableProducts) Table() []column.Column {
	return []column.Column{
		column.Text("name").Editable(), column.Text("category.name"), column.Money("price"),
		column.Number("stock").Editable(), column.Badge("status").Editable(), column.Boolean("active").Editable(),
	}
}

// Only Ana may change a product, and inactive ones don't exist.
type guardedProducts struct{ formProducts }

func (guardedProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: everyone,
		View:    func(*testapp.Product) auth.Ability[testapp.User] { return everyone() },
		Update: func(*testapp.Product) auth.Ability[testapp.User] {
			return func(_ context.Context, user *testapp.User) error { return auth.Allow(user.Name == "Ana") }
		},
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.WhereEq("active", true)
		},
	}
}

// edited is the body that changes one input from was to value.
func edited(name string, was, value any) map[string]any {
	return map[string]any{"field": name, "values": map[string]any{name: value}, "was": map[string]any{name: was}}
}

func stocked(t *testing.T, resources ...resource.Resource) (client *laraveltest.Client, product *testapp.Product, path string) {
	t.Helper()

	client = panelOf(t, resources)
	product = goods("Saw")
	product.Stock, product.Active = 2, true
	seed(t, client, product)

	return client, product, products + "/records/" + strconv.FormatInt(product.ID, 10)
}

func TestAFieldIsEditedOverTheAPI(t *testing.T) {
	t.Parallel()

	client, _, path := stocked(t, editableProducts{}, teamCategories{})

	var edits []string
	for _, c := range get[api.Resource](t, client, "/resources/products").Columns {
		edits = append(edits, c.Edits)
	}
	if got := strings.Join(edits, ","); got != "name,,,stock,status,active" {
		t.Errorf("got %q", got)
	}

	res := client.PatchJSON(path, edited("stock", "2", "7"))
	res.AssertOK()
	if got := decode[api.RecordDetail](t, res); *got.Values["stock"].Value != "7" || *got.Values["name"].Value != "Saw" || !got.CanUpdate {
		t.Errorf("got %s", res.Body)
	}

	res = client.PatchJSON(path, edited("stock", "2", "9"))
	res.AssertStatus(http.StatusConflict)
	got := decode[api.FieldConflict](t, res)
	if got.Message != "This value was changed since you saw it." || len(got.Values) != 1 || *got.Values["stock"].Value != "7" {
		t.Errorf("got %s", res.Body)
	}

	res = client.PatchJSON(path, edited("name", "Saw", ""))
	res.AssertStatus(http.StatusUnprocessableEntity)
	if got := decode[api.ErrorBody](t, res).Errors; len(got["name"]) != 1 {
		t.Errorf("got %s", res.Body)
	}
}

func TestAnEditIsRefusedLikeEverythingElse(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(_ context.Context, user *testapp.User) error { return auth.Allow(user.Name != "Outsider") }
		cfg.Resources = []resource.Resource{guardedProducts{}, teamCategories{}}
	}))
	as := func(name string) *laraveltest.Client {
		user := testapp.User{Name: name, Email: strings.ToLower(name) + "@example.com"}
		seed(t, client, &user)

		return client.NewBrowser().ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
	}
	mine, gone := goods("Saw"), goods("Axe")
	mine.Active = true
	seed(t, client, mine, gone)
	path := products + "/records/" + strconv.FormatInt(mine.ID, 10)
	ana := as("Ana")
	body := edited("stock", "0", "9")

	for what, tt := range map[string]struct {
		res    *webtest.Response
		status int
	}{
		"a guest":           {client.NewBrowser().WithHeader("Sec-Fetch-Site", "same-origin").PatchJSON(path, body), http.StatusUnauthorized},
		"an outsider":       {as("Outsider").PatchJSON(path, body), http.StatusForbidden},
		"a viewer":          {as("Ben").PatchJSON(path, body), http.StatusForbidden},
		"another site":      {ana.WithHeader("Sec-Fetch-Site", "cross-site").PatchJSON(path, body), http.StatusForbidden},
		"outside the scope": {ana.PatchJSON(products+"/records/"+strconv.FormatInt(gone.ID, 10), body), http.StatusNotFound},
		"no such resource":  {ana.PatchJSON("/admin/api/v1/resources/nope/records/1", body), http.StatusNotFound},
	} {
		if tt.res.Status != tt.status {
			t.Errorf("%s: got %d %s", what, tt.res.Status, tt.res.Body)
		}
	}
	if found, err := model.Query[testapp.Product]().Find(client.Context(), mine.ID); err != nil || found.Stock != 0 {
		t.Errorf("got %+v, %v", found, err)
	}

	ana.PatchJSON(path, body).AssertOK()
}

func TestAnEditAnswersWithNoSecret(t *testing.T) {
	t.Parallel()

	client, product, path := stocked(t, formProducts{}, teamCategories{})
	token := "api-token-value"
	product.APIToken, product.CostNote = &token, "cost-note-value"
	if err := model.Save(client.Context(), product); err != nil {
		t.Fatal(err)
	}

	// In order: each starts from what the one before left.
	for _, tt := range []struct {
		what   string
		body   map[string]any
		status int
	}{
		{"saved", edited("stock", "2", "3"), http.StatusOK},
		{"moved", edited("stock", "99", "4"), http.StatusConflict},
		{"invalid", edited("stock", "3", "-1"), http.StatusUnprocessableEntity},
		{"no such field", edited("cost_note", "", "x"), http.StatusNotFound},
	} {
		res := client.PatchJSON(path, tt.body)
		if res.Status != tt.status {
			t.Errorf("%s: got %d %s", tt.what, res.Status, res.Body)
		}
		for _, secret := range []string{token, "cost-note-value", "api_token", "cost_note"} {
			if strings.Contains(res.Body, secret) {
				t.Errorf("%s holds %q: %s", tt.what, secret, res.Body)
			}
		}
	}
}

func TestALiveCheckOfAnEditWritesNothing(t *testing.T) {
	t.Parallel()

	client, product, path := stocked(t, formProducts{}, teamCategories{})

	client.WithPrecognition().PatchJSON(path, edited("stock", "2", "9")).AssertStatus(http.StatusBadRequest)
	if found, err := model.Query[testapp.Product]().Find(client.Context(), product.ID); err != nil || found.Stock != 2 {
		t.Errorf("got %+v, %v", found, err)
	}
}

func TestAnEditsShapeIsChecked(t *testing.T) {
	t.Parallel()

	client, product, path := stocked(t, formProducts{}, teamCategories{})
	many := map[string]any{}
	for i := range 1000 {
		many["input"+strconv.Itoa(i)] = "x"
	}

	for what, tt := range map[string]struct {
		body   string
		status int
	}{
		"a list":           {`[]`, http.StatusBadRequest},
		"text":             {`"x"`, http.StatusBadRequest},
		"not JSON":         {`{`, http.StatusBadRequest},
		"a number field":   {`{"field":5}`, http.StatusBadRequest},
		"a number value":   {`{"field":"stock","values":{"stock":9},"was":{"stock":"2"}}`, http.StatusBadRequest},
		"a list of values": {`{"field":"stock","values":["9"],"was":{"stock":"2"}}`, http.StatusBadRequest},
		"too much text":    {`{"field":"name","values":{"name":"` + strings.Repeat("a", 3<<20) + `"}}`, http.StatusRequestEntityTooLarge},
	} {
		res := client.PatchBody(path, "application/json", []byte(tt.body))
		if res.Status != tt.status {
			t.Errorf("%s: got %d %.200s", what, res.Status, res.Body)
		}
	}
	res := client.PatchJSON(path, map[string]any{"field": "stock", "values": many, "was": many})
	if res.Status < 400 || res.Status >= 500 {
		t.Errorf("1000 inputs: got %d %.200s", res.Status, res.Body)
	}
	if found, err := model.Query[testapp.Product]().Find(client.Context(), product.ID); err != nil || found.Stock != 2 || found.Name != "Saw" {
		t.Errorf("got %+v, %v", found, err)
	}
}

type Survey struct {
	model.Model
	ID       int64
	Answered *bool
	Public   bool
}

type surveys struct{ resource.Base[Survey] }

func (surveys) Table() []column.Column {
	return []column.Column{column.Boolean("answered").Editable(), column.Boolean("public").Editable()}
}

func TestAColumnSaysWhetherItsToggleCanBeLeftUnset(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{surveys{}})

	var blank []bool
	for _, c := range get[api.Resource](t, client, "/resources/surveys").Columns {
		blank = append(blank, c.Blank)
	}
	if !slices.Equal(blank, []bool{true, false}) {
		t.Errorf("got %v", blank)
	}
}
