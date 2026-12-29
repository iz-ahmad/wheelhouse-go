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
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type tabbedProducts struct{ resource.Base[testapp.Product] }

func (tabbedProducts) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status"), filter.BelongsTo("category"), filter.NumberRange("price").Currency("EUR"),
		filter.DateRange("created_at"), filter.DateRange("released_on").Label("Released"),
	}
}

func (tabbedProducts) Tabs() []tab.Tab {
	stocked := func(below int64) func(context.Context, *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.Where("stock", "<", below)
		}
	}

	return []tab.Tab{tab.All(), tab.Where("running-low", stocked(10)), tab.Where("live", stocked(1000)).Label("On sale").NoCount()}
}

// narrowable is a panel with filters and tabs, and the key of the one category
// its user may see.
func narrowable(t *testing.T, with ...laraveltest.Option) (*laraveltest.Client, string) {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{tabbedProducts{}, teamCategories{}, refusedTags{}, secretProfiles{}}
	}), with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value"}
	seed(t, client, &user)
	mine, theirs := testapp.Category{TeamID: 1, Name: "Tools"}, testapp.Category{TeamID: 2, Name: "Hidden"}
	seed(t, client, &mine, &theirs)
	saw, axe, nail := goods("Saw"), goods("Axe"), goods("Nail")
	saw.Status, saw.CategoryID, saw.Stock = testapp.Live, &mine.ID, 3
	axe.Status, axe.CategoryID, axe.Stock = testapp.Draft, &theirs.ID, 50
	nail.Status, nail.Stock = testapp.Live, 500
	seed(t, client, saw, axe, nail)

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), strconv.FormatInt(mine.ID, 10)
}

func TestAResourceDescribesItsFiltersAndTabs(t *testing.T) {
	t.Parallel()

	client, _ := narrowable(t)
	got := get[api.Resource](t, client, "/resources/products")

	want := []api.Filter{
		{Name: "status", Label: "Status", Kind: "select", Options: []api.Choice{
			{Value: "draft", Label: "Draft"}, {Value: "live", Label: "Live"}, {Value: "out_of_stock", Label: "Out of stock"},
		}},
		{Name: "category", Label: "Category", Kind: "belongs_to"},
		{Name: "price", Label: "Price", Kind: "number_range", Currency: "EUR"},
		{Name: "created_at", Label: "Created at", Kind: "date_range", Moment: true},
		{Name: "released_on", Label: "Released", Kind: "date_range"},
	}
	if !reflect.DeepEqual(got.Filters, want) {
		t.Errorf("got filters %+v", got.Filters)
	}
	tabs := []api.Tab{{Name: "all", Label: "All", Count: true}, {Name: "running-low", Label: "Running low", Count: true}, {Name: "live", Label: "On sale"}}
	if !reflect.DeepEqual(got.Tabs, tabs) {
		t.Errorf("got tabs %+v", got.Tabs)
	}

	bare := get[api.Resource](t, store(t), "/resources/users")
	if bare.Filters == nil || len(bare.Filters) != 0 || bare.Tabs == nil || len(bare.Tabs) != 0 {
		t.Errorf("a resource without them: %+v, %+v", bare.Filters, bare.Tabs)
	}
}

func TestAListIsFilteredAndSaysSo(t *testing.T) {
	t.Parallel()

	client, tools := narrowable(t)
	query := url.Values{"filter": {"status:live", "category:" + tools, "nope:1"}, "tab": {"running-low"}}

	got := get[api.Records](t, client, "/resources/products/records?"+query.Encode())

	want := []api.AppliedFilter{
		{Name: "status", Choices: []api.Choice{{Value: "live", Label: "Live"}}},
		{Name: "category", Choices: []api.Choice{{Value: tools, Label: "Tools"}}},
	}
	if len(got.Data) != 1 || got.Data[0].Cells["name"].Value == nil || *got.Data[0].Cells["name"].Value != "Saw" || *got.Total != 1 ||
		got.Tab != "running-low" || !reflect.DeepEqual(got.Filters, want) {
		t.Errorf("got %+v", got)
	}

	all := get[api.Records](t, client, "/resources/products/records")
	if len(all.Data) != 3 || all.Tab != "all" || all.Filters == nil || len(all.Filters) != 0 {
		t.Errorf("unfiltered: %d rows, tab %q, %+v", len(all.Data), all.Tab, all.Filters)
	}
}

func TestTabCounts(t *testing.T) {
	t.Parallel()

	client, _ := narrowable(t)
	got := get[api.TabCounts](t, client, "/resources/products/tabs?filter=status:draft").Counts

	if len(got) != 2 || got["all"].Count != 3 || got["running-low"].Count != 1 {
		t.Errorf("got %v", got)
	}
}

func TestFilterOptionsFollowTheRelatedPolicy(t *testing.T) {
	t.Parallel()

	client, _ := narrowable(t)

	got := get[api.Options](t, client, "/resources/products/filters/category/options")
	if len(got.Options) != 1 || got.Options[0].Label != "Tools" || got.More {
		t.Errorf("got %+v", got)
	}
	if got := get[api.Options](t, client, "/resources/products/filters/category/options?search=hid"); len(got.Options) != 0 {
		t.Errorf("a hidden category is offered: %+v", got)
	}
	for _, name := range []string{"status", "nope"} {
		client.GetJSON("/admin/api/v1/resources/products/filters/" + name + "/options").AssertStatus(http.StatusNotFound)
	}
	client.GetJSON("/admin/api/v1/resources/products/filters/category/options?search=" + strings.Repeat("a", 101)).
		AssertStatus(http.StatusUnprocessableEntity)
}

func TestARefusedResourceHasNoFiltersOrCounts(t *testing.T) {
	t.Parallel()

	client, _ := narrowable(t)

	for _, path := range []string{"/tabs", "/filters/category/options"} {
		client.GetJSON("/admin/api/v1/resources/tags" + path).AssertStatus(http.StatusForbidden)
		client.GetJSON("/admin/api/v1/resources/profiles" + path).AssertStatus(http.StatusNotFound)
		client.GetJSON("/admin/api/v1/resources/nothing" + path).AssertStatus(http.StatusNotFound)
	}
}

func TestTooManyFiltersAreRefused(t *testing.T) {
	t.Parallel()

	client, _ := narrowable(t)
	send := func(values ...string) string {
		return "/resources/products/records?" + url.Values{"filter": values}.Encode()
	}

	if got := get[api.Records](t, client, send(slices.Repeat([]string{"status:live"}, 100)...)); len(got.Data) != 2 {
		t.Errorf("100 filters: %d rows", len(got.Data))
	}
	res := client.GetJSON("/admin/api/v1" + send(slices.Repeat([]string{"status:live"}, 101)...))
	res.AssertStatus(http.StatusUnprocessableEntity)
	if body := decode[api.ErrorBody](t, res); len(body.Errors["filter"]) != 1 {
		t.Errorf("got %s", res.Body)
	}
	got := get[api.Records](t, client, send("status:"+strings.Repeat("x", 201-len("status:"))))
	if len(got.Data) != 3 || len(got.Filters) != 0 {
		t.Errorf("a long one: %d rows, %+v", len(got.Data), got.Filters)
	}
}

func TestFiltersAndTabsAreTranslated(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"es.json": {Data: []byte(
			`{"Status":"Estado","Live":"En venta","On sale":"Rebajas","All":"Todos","Tools":"Herramientas"}`)}}
	})
	client, tools := narrowable(t, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "es"}))

	got := get[api.Resource](t, client, "/resources/products")
	if got.Filters[0].Label != "Estado" || got.Filters[0].Options[1].Label != "En venta" || got.Tabs[0].Label != "Todos" || got.Tabs[2].Label != "Rebajas" {
		t.Errorf("got %+v, %+v", got.Filters[0], got.Tabs)
	}

	applied := get[api.Records](t, client, "/resources/products/records?filter=status:live&filter=category:"+tools).Filters
	if applied[0].Choices[0].Label != "En venta" || applied[1].Choices[0].Label != "Tools" {
		t.Errorf("a record's title is data: %+v", applied)
	}
}
