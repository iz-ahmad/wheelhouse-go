package wheelhouse_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type searchedProducts struct{ resource.Base[testapp.Product] }

func (searchedProducts) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(), column.Text("category.name"), column.Badge("status"),
		column.Number("stock").Sum(), column.Money("price"), column.Date("released_on"), column.DateTime("created_at"),
	}
}

func (searchedProducts) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("status"), filter.NumberRange("price").Currency("EUR")}
}

const (
	cantApply = "This advanced filter can't be applied. Change it or clear it."
	inStock   = `{"all":[["stock","between","10.."]]}`
)

type hardware struct {
	client *laraveltest.Client
	user   testapp.User
	tools  *testapp.Category
}

// selling is a panel with a saw in the user's own category, an axe in another
// team's and a nail in none.
func selling(t *testing.T, resources []resource.Resource, with ...laraveltest.Option) hardware {
	t.Helper()

	if resources == nil {
		resources = []resource.Resource{searchedProducts{}, teamCategories{}}
	}
	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = resources
		cfg.Exports = wheelhouse.Exports{Direct: 1, Queue: true}
	}, with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	seed(t, client, &user)
	tools, theirs := &testapp.Category{TeamID: 1, Name: "Tools"}, &testapp.Category{TeamID: 2, Name: "Hidden"}
	seed(t, client, tools, theirs)
	saw, axe, nail := goods("Saw"), goods("Axe"), goods("Nail")
	saw.Stock, saw.CategoryID = 3, &tools.ID
	axe.Stock, axe.CategoryID = 50, &theirs.ID
	nail.Stock = 500
	seed(t, client, saw, axe, nail)

	return hardware{client: client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), user: user, tools: tools}
}

func asking(expression string) string { return "?" + url.Values{"where": {expression}}.Encode() }

func (h hardware) inTools() string {
	return `{"all":[["category","any_of","` + strconv.FormatInt(h.tools.ID, 10) + `"]]}`
}

func namesOf(found api.Records) []string {
	var names []string
	for _, record := range found.Data {
		names = append(names, *record.Cells["name"].Value)
	}
	slices.Sort(names)

	return names
}

func over10000(expression string) map[string]any {
	return map[string]any{"_matching": map[string]any{"count": 10_001, "left": 10_001, "where": expression}}
}

func remaining(t *testing.T, client *laraveltest.Client) []string {
	t.Helper()

	all, err := model.Query[testapp.Product]().OrderBy("name").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, product := range all {
		names = append(names, product.Name)
	}

	return names
}

func TestAnExpressionNarrowsEverything(t *testing.T) {
	t.Parallel()

	h := selling(t, nil, laraveltest.FakeDisk())
	queued := queuetest.New(h.client)

	if got := namesOf(get[api.Records](t, h.client, "/resources/products/records"+asking(inStock))); !slices.Equal(got, []string{"Axe", "Nail"}) {
		t.Errorf("listed %v", got)
	}
	if got := get[api.Counted](t, h.client, "/resources/products/matching"+asking(inStock)); got.Count != 2 {
		t.Errorf("counted %+v", got)
	}
	totals := get[api.Totals](t, h.client, "/resources/products/totals"+asking(inStock))
	if got := totals.Data["stock"]; len(got) != 1 || *got[0].Values[0].Value != "550" {
		t.Errorf("totalled %+v", got)
	}

	found := get[api.Records](t, h.client, "/resources/products/records"+asking(h.inTools()))
	want := []api.AppliedWhere{{Field: "category", Choices: []api.Choice{{Value: strconv.FormatInt(h.tools.ID, 10), Label: "Tools"}}}}
	if !reflect.DeepEqual(found.Where, want) || !slices.Equal(namesOf(found), []string{"Saw"}) {
		t.Errorf("got %v, %+v", namesOf(found), found.Where)
	}
	if got := get[api.Records](t, h.client, "/resources/products/records"); got.Where == nil || len(got.Where) != 0 {
		t.Errorf("without one: %+v", got.Where)
	}

	one := h.client.PostJSON(exportPath+asking(`{"all":[["stock","between","100.."]]}`), map[string]any{"format": "csv"}).AssertOK()
	if !strings.Contains(one.Body, "Nail") || strings.Contains(one.Body, "Axe") || strings.Contains(one.Body, "Saw") {
		t.Errorf("exported %q", one.Body)
	}

	e := decode[api.Export](t, h.client.PostJSON(exportPath+asking(inStock), map[string]any{"format": "csv"}).AssertStatus(http.StatusAccepted))
	h.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()
	ctx := h.client.Context()
	kept, err := saved.AnyExport(ctx, e.ID)
	if err != nil || kept.State != saved.Ready {
		t.Fatalf("got %+v, %v", kept, err)
	}
	file, err := storage.From(ctx).Get(ctx, kept.Path)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(file); !strings.Contains(text, "Nail") || !strings.Contains(text, "Axe") || strings.Contains(text, "Saw") {
		t.Errorf("exported in the background %q", text)
	}

	res := h.client.PostJSON("/admin/api/v1/resources/products/actions/delete/selection",
		map[string]any{"_matching": map[string]any{"count": 2, "left": 2, "where": inStock}})
	if got := decode[api.BulkResult](t, res.AssertOK()); got.Done != 2 {
		t.Errorf("deleted %+v", got)
	}
	if got := remaining(t, h.client); !slices.Equal(got, []string{"Saw"}) {
		t.Errorf("kept %v", got)
	}
}

func TestAnExpressionThatCantBeReadIsRefusedEverywhere(t *testing.T) {
	t.Parallel()

	h := selling(t, nil, laraveltest.Queue("database"), laraveltest.FakeDisk())
	// Spaces inside it, which nothing trims off.
	long := "{" + strings.Repeat(" ", 2001-len(inStock)) + inStock[1:]

	for name, tt := range map[string]struct{ expression, says string }{
		"an unknown field": {`{"all":[["nope","is","x"]]}`, cantApply},
		"too long":         {long, `"where"`},
	} {
		for _, path := range []string{"records", "matching", "totals"} {
			res := h.client.GetJSON("/admin/api/v1/resources/products/" + path + asking(tt.expression))
			res.AssertStatus(http.StatusUnprocessableEntity)
			if !strings.Contains(res.Body, tt.says) {
				t.Errorf("%s, %s: %s", name, path, res.Body)
			}
		}
		export := h.client.PostJSON(exportPath+asking(tt.expression), map[string]any{"format": "csv"})
		selection := h.client.PostJSON("/admin/api/v1/resources/products/actions/delete/selection",
			map[string]any{"_matching": map[string]any{"count": 3, "left": 3, "where": tt.expression}})
		queue := h.client.PostJSON("/admin/api/v1/resources/products/actions/delete/queue", over10000(tt.expression))
		for what, res := range map[string]struct {
			status int
			body   string
		}{
			"export":    {export.Status, export.Body},
			"selection": {selection.Status, selection.Body},
			"queue":     {queue.Status, queue.Body},
		} {
			if res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, tt.says) {
				t.Errorf("%s, %s: got %d %s", name, what, res.status, res.body)
			}
		}
	}
	if got := remaining(t, h.client); len(got) != 3 {
		t.Errorf("kept %v", got)
	}
}

func TestAQueuedExportStopsWhenItsExpressionNoLongerReads(t *testing.T) {
	t.Parallel()

	h := selling(t, nil, laraveltest.FakeDisk())
	queued := queuetest.New(h.client)
	seed(t, h.client, &testapp.Product{Name: "Plane", CategoryID: &h.tools.ID, Price: testapp.Money{Currency: "EUR"}})
	e := decode[api.Export](t, h.client.PostJSON(exportPath+asking(h.inTools()), map[string]any{"format": "csv"}).AssertStatus(http.StatusAccepted))
	// The category is another team's by the time the job runs.
	ctx := h.client.Context()
	h.tools.TeamID = 2
	if err := model.Save(ctx, h.tools); err != nil {
		t.Fatal(err)
	}

	h.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

	got, err := saved.AnyExport(ctx, e.ID)
	if err != nil || got.State != saved.Failed || got.Problem != cantApply {
		t.Errorf("got %+v, %v", got, err)
	}
}

type unfiltering struct{ searchedProducts }

// unseenCategories is a resource nobody may open.
type unseenCategories struct{ teamCategories }

func (unseenCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{
		AllRecords: true,
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Deny("no") }
		},
	}
}

func (unfiltering) Meta() resource.Meta {
	return resource.Meta{NoAdvancedFilter: true}
}

func TestConditionsAreDescribed(t *testing.T) {
	t.Parallel()

	h := selling(t, nil)
	text := []string{"contains", "lacks", "starts", "ends", "is", "is_not", "empty", "filled"}
	ranges := []string{"between", "outside"}
	want := []api.Condition{
		{Name: "status", Label: "Status", Kind: "select", Operators: []string{"any_of", "none_of"}, Options: []api.Choice{
			{Value: "draft", Label: "Draft"}, {Value: "live", Label: "Live"}, {Value: "out_of_stock", Label: "Out of stock"},
		}},
		{Name: "price", Label: "Price", Kind: "number_range", Operators: ranges, Currency: "EUR"},
		{Name: "name", Label: "Name", Kind: "text", Operators: text},
		{Name: "category", Label: "Category", Kind: "belongs_to", Operators: []string{"any_of", "none_of", "empty", "filled"}},
		{Name: "stock", Label: "Stock", Kind: "number_range", Operators: ranges},
		{Name: "released_on", Label: "Released on", Kind: "date_range", Operators: []string{"between", "outside", "empty", "filled"}},
		{Name: "created_at", Label: "Created at", Kind: "date_range", Operators: ranges, Moment: true},
	}
	if got := get[api.Resource](t, h.client, "/resources/products").Conditions; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}

	for name, tt := range map[string]struct {
		resources []resource.Resource
		without   string
	}{
		"a refused resource": {[]resource.Resource{searchedProducts{}, unseenCategories{}}, "category"},
		"turned off":         {[]resource.Resource{unfiltering{}, teamCategories{}}, "name"},
	} {
		got := get[api.Resource](t, selling(t, tt.resources).client, "/resources/products").Conditions
		if got == nil || slices.ContainsFunc(got, func(c api.Condition) bool { return c.Name == tt.without }) {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestPickingForACondition(t *testing.T) {
	t.Parallel()

	h := selling(t, nil)

	got := get[api.Options](t, h.client, "/resources/products/filters/category/options")
	if want := []api.Choice{{Value: strconv.FormatInt(h.tools.ID, 10), Label: "Tools"}}; !reflect.DeepEqual(got.Options, want) {
		t.Errorf("got %+v", got.Options)
	}
	for _, name := range []string{"stock", "status", "nope"} {
		h.client.GetJSON("/admin/api/v1/resources/products/filters/" + name + "/options").AssertStatus(http.StatusNotFound)
	}
	// Nor what the user may not list.
	closed := selling(t, []resource.Resource{searchedProducts{}, unseenCategories{}})
	closed.client.GetJSON("/admin/api/v1/resources/products/filters/category/options").AssertForbidden()
}

func TestAnExpressionCountsAsASearch(t *testing.T) {
	t.Parallel()

	h := selling(t, nil)
	h.client.Freeze()

	for range 240 {
		h.client.GetJSON("/admin/api/v1/resources/products/records" + asking(inStock)).AssertOK()
	}
	for _, path := range []string{"records", "matching", "totals"} {
		limited(t, h.client.GetJSON("/admin/api/v1/resources/products/"+path+asking(inStock)))
	}
	h.client.GetJSON("/admin/api/v1/resources/products/records").AssertOK()
}

func TestAViewKeepsALongExpression(t *testing.T) {
	t.Parallel()

	client := saving(t)

	kept(t, client, "long", "where="+strings.Repeat("a", 7994))
	client.PostJSON(productViews, api.ViewInput{Name: "longer", Query: "where=" + strings.Repeat("a", 7995)}).
		AssertStatus(http.StatusUnprocessableEntity)
}
