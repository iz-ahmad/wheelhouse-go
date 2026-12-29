package wheelhouse_test

import (
	"net/http"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// cappedCategories are a team's categories, counted up to the cap.
type cappedCategories struct{ teamCategories }

func (cappedCategories) Meta() resource.Meta {
	return resource.Meta{Count: true, Total: resource.CappedTotal}
}

func (cappedCategories) Table() []column.Column {
	return []column.Column{column.Text("name").Searchable()}
}

func (cappedCategories) Tabs() []tab.Tab { return []tab.Tab{tab.All()} }

type uncountedTags struct{ resource.Base[testapp.Tag] }

func (uncountedTags) Meta() resource.Meta {
	return resource.Meta{Count: true, Total: resource.NoTotal}
}

func TestCountsSayWhetherThereAreMore(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{cappedCategories{}, uncountedTags{}})
	seed(t, client, &testapp.Category{TeamID: 1, Name: "Tools"}, &testapp.Category{TeamID: 1, Name: "Toys"},
		&testapp.Category{TeamID: 2, Name: "Tools"})
	seed(t, client, &testapp.Tag{Name: "new"})
	const categories = "/resources/categories"

	list := get[api.Records](t, client, categories+"/records")
	if list.Total == nil || *list.Total != 2 || list.TotalCapped {
		t.Errorf("got total %v, capped %v", list.Total, list.TotalCapped)
	}
	if got := get[api.TabCounts](t, client, categories+"/tabs").Counts["all"]; got != (api.Counted{Count: 2}) {
		t.Errorf("tab: %+v", got)
	}
	menu := get[api.Counts](t, client, "/counts").Counts
	if len(menu) != 1 || menu["categories"] != (api.Counted{Count: 2}) {
		t.Errorf("menu: %+v", menu)
	}
	if tags := get[api.Records](t, client, "/resources/tags/records"); tags.Total != nil || tags.TotalCapped {
		t.Errorf("uncounted: total %v", tags.Total)
	}
}

func TestMatchingSaysHowManyTheListHolds(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{cappedCategories{}, uncountedTags{}, closedProducts{actionProducts{count: &acting{}}}})
	seed(t, client, &testapp.Category{TeamID: 1, Name: "Tools"}, &testapp.Category{TeamID: 1, Name: "Toys"},
		&testapp.Category{TeamID: 2, Name: "Tools"})
	seed(t, client, &testapp.Tag{Name: "new"}, &testapp.Tag{Name: "old"})
	seed(t, client, goods("lamp"))

	for path, want := range map[string]int{
		"/resources/categories/matching":              2,
		"/resources/categories/matching?search=Tools": 1,
		"/resources/categories/matching?tab=all":      2,
		"/resources/tags/matching":                    2,
	} {
		if got := get[api.Counted](t, client, path); got != (api.Counted{Count: want}) {
			t.Errorf("%s: got %+v, want %d", path, got, want)
		}
	}
	client.GetJSON("/admin/api/v1/resources/products/matching").AssertStatus(http.StatusForbidden)
	client.GetJSON("/admin/api/v1/resources/nothing/matching").AssertStatus(http.StatusNotFound)
}
