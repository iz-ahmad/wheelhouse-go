package wheelhouse_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func totalledColumns() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(), column.Money("price").Sum(), column.Number("stock").Sum().Count(),
	}
}

// Inactive products don't exist.
type totalledGoods struct{ guardedProducts }

func (totalledGoods) Table() []column.Column { return totalledColumns() }

type refusedTotals struct{ resource.Base[testapp.Product] }

func (refusedTotals) Table() []column.Column { return totalledColumns() }

func (refusedTotals) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		AllRecords: true,
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Deny("no") }
		},
	}
}

// figures writes a column's totals, such as "sum 5 EUR".
func figures(totals []api.Total) string {
	var out []string
	for _, total := range totals {
		line := total.Of
		for _, value := range total.Values {
			written := "-"
			if value.Value != nil {
				written = *value.Value
			}
			line += " " + strings.TrimSpace(written+" "+value.Currency)
		}
		out = append(out, line)
	}

	return strings.Join(out, ", ")
}

func TestTheTotalsFollowTheList(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{totalledGoods{}, teamCategories{}})
	saw, nail, gone := goods("Saw"), goods("Nail"), goods("Gone")
	saw.Stock, saw.Active = 2, true
	nail.Stock, nail.Active = 40, true
	gone.Stock, gone.Active = 500, false
	seed(t, client, saw, nail, gone)

	for query, want := range map[string][2]string{
		"":                  {"sum 3998 EUR", "sum 42, count 2"},
		"search=saw":        {"sum 1999 EUR", "sum 2, count 1"},
		"filter=nope%3A1":   {"sum 3998 EUR", "sum 42, count 2"},
		"search=nothing":    {"sum", "sum -, count 0"},
		"sort=name&page=99": {"sum 3998 EUR", "sum 42, count 2"},
	} {
		got := get[api.Totals](t, client, "/resources/products/totals?"+query)
		if figures(got.Data["price"]) != want[0] || figures(got.Data["stock"]) != want[1] || got.SearchFallback {
			t.Errorf("%q: got %q and %q", query, figures(got.Data["price"]), figures(got.Data["stock"]))
		}
	}
}

func TestTotalsAreRefusedLikeTheList(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{refusedTotals{}, teamCategories{}})
	for path, want := range map[string]int{
		"/resources/products/totals":                                                         http.StatusForbidden,
		"/resources/nothing/totals":                                                          http.StatusNotFound,
		"/resources/categories/totals?search=" + strings.Repeat("a", 101):                    http.StatusUnprocessableEntity,
		"/resources/categories/totals?" + url.Values{"filter": make([]string, 101)}.Encode(): http.StatusUnprocessableEntity,
	} {
		client.GetJSON("/admin/api/v1" + path).AssertStatus(want)
	}
}

func TestAListWithoutTotalsAnswersNone(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{teamCategories{}})

	res := client.GetJSON("/admin/api/v1/resources/categories/totals")

	res.AssertOK()
	if !strings.Contains(res.Body, `"data":{}`) {
		t.Errorf("got %s", res.Body)
	}
}
