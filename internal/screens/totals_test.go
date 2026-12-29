package screens_test

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type totalledProducts struct {
	resource.Base[testapp.Product]
	columns []column.Column
	meta    resource.Meta
}

func (t totalledProducts) Meta() resource.Meta    { return t.meta }
func (t totalledProducts) Table() []column.Column { return t.columns }

type totalledMeetings struct{ resource.Base[testapp.Meeting] }

func (totalledMeetings) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.Money("deposit").Currency("EUR").Cents().Sum().Avg(),
		column.Number("ratio").Sum().Max(),
		column.DateTime("starts_at").Min().Count(),
	}
}

// lines writes totals one to a line: column, what, then each value and its
// currency, with a "+" when some were left out.
func lines(t *testing.T, a app, s *screens.Screen, req screens.Request) []string {
	t.Helper()

	totals, _, err := s.Totals(a.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for name, list := range totals {
		for _, total := range list {
			line := name + " " + total.Of
			for _, value := range total.Values {
				written := "-"
				if value.Value != nil {
					written = *value.Value
				}
				line += " " + strings.TrimSpace(written+" "+value.Currency)
				if value.Decimals != nil {
					line += "/" + strconv.Itoa(*value.Decimals)
				}
			}
			if total.More {
				line += " +"
			}
			out = append(out, line)
		}
	}
	slices.Sort(out)

	return out
}

func weighed(name string, stock, amount int64, currency, weight string) *testapp.Product {
	out := product(name)
	out.Stock, out.Price = stock, testapp.Money{Amount: amount, Currency: currency}
	if weight != "" {
		value := numeric.MustParse(weight)
		out.Weight = &value
	}

	return out
}

func TestTotalsAreWrittenAsTheColumnShowsThem(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, weighed("a", 1, 1, "EUR", "1"), weighed("b", 1, 1, "EUR", "1"), weighed("c", 2, 2, "EUR", "2"),
		weighed("d", 0, 1, "JPY", ""), weighed("e", 0, 2, "JPY", ""))
	s := screen(t, totalledProducts{columns: []column.Column{
		column.Text("name").Searchable().Count(),
		column.Money("price").Sum().Avg().Min().Count(),
		column.Number("stock").Avg().Sum().Max(),
		column.Decimal("weight").Avg(),
	}})

	got := lines(t, a, s, screens.Request{})

	// An average is rounded half away from zero: money to its smallest unit,
	// others to two places.
	want := []string{
		"name count 5",
		"price avg 1 EUR 2 JPY", "price count 5", "price min 1 EUR 1 JPY", "price sum 4 EUR 3 JPY",
		"stock avg 0.80", "stock max 2", "stock sum 4",
		"weight avg 1.33",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	// In the order the column asks, and over what is searched for.
	totals, _, err := s.Totals(a.ctx, screens.Request{Search: "c"})
	if err != nil || len(totals["stock"]) != 3 || totals["stock"][0].Of != "avg" || *totals["stock"][1].Values[0].Value != "2" {
		t.Errorf("got %+v, %v", totals["stock"], err)
	}
}

func TestTotalsOfNoRecordsAreEmptyAndCountNone(t *testing.T) {
	t.Parallel()

	a := start(t)
	s := screen(t, totalledProducts{columns: []column.Column{
		column.Money("price").Sum().Count(),
		column.Number("stock").Sum().Avg().Min(),
	}})

	got := lines(t, a, s, screens.Request{})

	want := []string{"price count 0", "price sum", "stock avg -", "stock min -", "stock sum -"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestOnlyTenCurrenciesAreShown(t *testing.T) {
	t.Parallel()

	a := start(t)
	for i := range 11 {
		create(t, a, weighed("p"+strconv.Itoa(i), 0, 1, "A"+string(rune('A'+i))+"X", ""))
	}
	s := screen(t, totalledProducts{columns: []column.Column{column.Money("price").Sum()}})

	totals, _, err := s.Totals(a.ctx, screens.Request{})

	if err != nil || len(totals["price"]) != 1 || len(totals["price"][0].Values) != 10 || !totals["price"][0].More {
		t.Errorf("got %+v, %v", totals, err)
	}
}

func TestAmountsInOneCurrencyFloatsAndDatesAreTotalled(t *testing.T) {
	t.Parallel()

	a := start(t)
	one, two := int64(1), int64(2)
	ratio := 0.1
	create(t, a,
		&testapp.Meeting{Name: "a", Deposit: &one, Ratio: &ratio, Fee: testapp.Fee{Currency: "EUR"}},
		&testapp.Meeting{Name: "b", Deposit: &two, Fee: testapp.Fee{Currency: "EUR"}})

	got := lines(t, a, screen(t, totalledMeetings{}), screens.Request{})

	want := []string{
		"deposit avg 2 EUR/2", "deposit sum 3 EUR/2", "ratio max 0.1", "ratio sum 0.1",
		"starts_at count 0", "starts_at min -",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestAListWithoutTotalsReadsNothing(t *testing.T) {
	t.Parallel()

	a := start(t)
	s := screen(t, resource.Of[testapp.Product]())
	*a.sql = nil

	totals, fallback, err := s.Totals(a.ctx, screens.Request{})

	if err != nil || fallback || totals == nil || len(totals) != 0 || len(*a.sql) != 0 {
		t.Errorf("got %v %v %v after %q", totals, fallback, err, *a.sql)
	}
}

func TestATotalThatCannotBeStopsTheStart(t *testing.T) {
	t.Parallel()

	for want, r := range map[string]resource.Resource{
		`Table: column.Text("name") has Sum, which is for numbers and money.`: totalledProducts{
			columns: []column.Column{column.Text("name").Sum()},
		},
		`Table: column.Boolean("active") has Avg, which is for numbers and money.`: totalledProducts{
			columns: []column.Column{column.Boolean("active").Avg()},
		},
		`Table: column.Text("name") has Min, which is for numbers, money and dates.`: totalledProducts{
			columns: []column.Column{column.Text("name").Min()},
		},
		`Table: column.Number("category.id") has Count, but a related column can't be totalled.`: totalledProducts{
			columns: []column.Column{column.Number("category.id").Count()},
		},
		`Table: column.Number("stock") has Sum, but Meta.Total is NoTotal, so the list isn't read to its end.`: totalledProducts{
			columns: []column.Column{column.Number("stock").Sum()}, meta: resource.Meta{Total: resource.NoTotal},
		},
		`Meta.Total is 9, which isn't one of them.`: totalledProducts{
			columns: []column.Column{column.Number("stock")}, meta: resource.Meta{Total: 9},
		},
	} {
		if got := startupProblems(r, true); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// A column with Display is told to the interface as text, so a total says for
// itself how its value is written.
func TestATotalSaysHowItIsWritten(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, weighed("a", 2, 100, "EUR", "1.5"))
	shown := func(context.Context, any) string { return "shown" }
	s := screen(t, totalledProducts{columns: []column.Column{
		column.Money("price").Display(shown).Sum().Count(),
		column.Decimal("weight").Max(),
		column.Number("stock").Display(shown).Avg(),
	}})

	totals, _, err := s.Totals(a.ctx, screens.Request{})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for name, list := range totals {
		for _, total := range list {
			got[name+" "+total.Of] = string(total.Kind)
		}
	}
	want := map[string]string{"price sum": "money", "price count": "number", "weight max": "decimal", "stock avg": "number"}
	if !maps.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

// PostgreSQL and MySQL answer with a decimal column's own places, zeros and
// all, and SQLite without them: an average is rounded alike.
func TestAnAverageOfDecimalsKeepsThePlacesItsSumNeeds(t *testing.T) {
	t.Parallel()

	for weights, want := range map[string]string{"1 1 2": "1.33", "1.125 1 2": "1.375", "0.5 0.5": "0.50"} {
		a := start(t)
		for i, weight := range strings.Fields(weights) {
			create(t, a, weighed("p"+strconv.Itoa(i), 0, 1, "EUR", weight))
		}
		s := screen(t, totalledProducts{columns: []column.Column{column.Decimal("weight").Avg()}})

		if got := lines(t, a, s, screens.Request{}); !slices.Equal(got, []string{"weight avg " + want}) {
			t.Errorf("%s: got %q", weights, got)
		}
	}
}
