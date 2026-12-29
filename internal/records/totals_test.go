package records_test

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

var everyMeasure = []string{"sum", "min", "max", "count"}

func stored[T any](t *testing.T, ctx context.Context, rows ...*T) {
	t.Helper()

	for _, row := range rows {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
}

func priced(name string, stock, amount int64, currency string) *testapp.Product {
	return &testapp.Product{Name: name, Status: testapp.Draft, Stock: stock, Price: testapp.Money{Amount: amount, Currency: currency}}
}

func totals[T any](t *testing.T, ctx context.Context, q records.Query, measures ...records.Measure) records.Sums {
	t.Helper()

	got, err := records.Of[T]().Totals(ctx, q, measures, 11)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// figure is a total as text, or "-" when there is none.
func figure(value any) string {
	switch value := value.(type) {
	case nil:
		return "-"
	case *numeric.Decimal:
		if value == nil {
			return "-"
		}

		return value.String()
	case numeric.Decimal:
		return value.String()
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case date.Date:
		return value.String()
	case time.Time:
		return value.UTC().Format(time.RFC3339)
	default:
		return "a " + reflect.TypeOf(value).String()
	}
}

func written(s records.Summed) string {
	return strings.Join([]string{strconv.FormatInt(s.Count, 10), figure(s.Sum), figure(s.Min), figure(s.Max)}, " ")
}

func TestTotalsAreOfTheListsRows(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for i, name := range []string{"apple", "apricot", "banana", "cherry", "date", "apple pie", "grape"} {
		row := priced(name, int64(i+1), 100, "EUR")
		if i%2 == 0 {
			row.Status = testapp.Live
		}
		stored(t, ctx, row)
	}
	orScope := func(q any) any {
		return q.(*model.Builder[testapp.Product]).WhereEq("status", testapp.Live).OrWhereEq("name", "banana")
	}
	union := func(q any) any {
		return q.(*model.Builder[testapp.Product]).WhereEq("status", testapp.Live).
			Union(model.Query[testapp.Product]().WhereEq("name", "apricot"))
	}
	apples := func(q any) any { return q.(*model.Builder[testapp.Product]).WhereContains("name", "ap") }
	// Each product joins every other of its status, and the list shows it once.
	twins := func(q any) any {
		return q.(*model.Builder[testapp.Product]).Join("products as twin", "status", "=", "twin.status").Distinct()
	}

	grouped := func(q any) any {
		return q.(*model.Builder[testapp.Product]).Join("products as twin", "status", "=", "twin.status").GroupBy("products.id")
	}

	for what, q := range map[string]records.Query{
		"everything": {Scope: records.Everything},
		"an OrWhere": {Scope: orScope},
		"a union":    {Scope: union},
		"a distinct": {Scope: twins},
		"a group by": {Scope: grouped},
		"a tab":      {Scope: orScope, Narrow: apples},
		"a filter":   {Scope: records.Everything, Matches: []records.Match{{Column: "stock", From: int64(2), To: int64(5)}}},
		"a search":   {Scope: records.Everything, Search: "ap", SearchIn: []string{"name"}},
		"none":       {Scope: records.Everything, Search: "kiwi", SearchIn: []string{"name"}},
	} {
		q.Columns, q.Sort, q.Key = []string{"stock"}, "id", "id"
		var rows, sum int64
		for page := 1; ; page++ {
			q.Page = pagination.Page{Number: page, Size: 2}
			listed, err := records.Of[testapp.Product]().List(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, record := range listed.Records {
				rows, sum = rows+1, sum+record.(*testapp.Product).Stock
			}
			if !listed.More {
				break
			}
		}

		got := totals[testapp.Product](t, ctx, q, records.Measure{Column: "stock", Of: everyMeasure}).Plain["stock"]

		added := "-"
		if rows > 0 {
			added = strconv.FormatInt(sum, 10)
		}
		if got.Count != rows || figure(got.Sum) != added {
			t.Errorf("%s: got %s, want %d rows adding to %s", what, written(got), rows, added)
		}
	}
}

func TestTotalsNeverLeaveTheScope(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	mine, theirs := priced("mine", 2, 100, "EUR"), priced("theirs", 500, 900, "USD")
	mine.Status = testapp.Live
	stored(t, ctx, mine, theirs)

	for what, scope := range map[string]records.Scope{
		"an OrWhere": func(q any) any {
			return q.(*model.Builder[testapp.Product]).WhereEq("status", testapp.Live).OrWhereEq("name", "nothing")
		},
		"a union": func(q any) any {
			return q.(*model.Builder[testapp.Product]).WhereEq("status", testapp.Live).
				Union(model.Query[testapp.Product]().WhereEq("name", "nothing"))
		},
	} {
		got := totals[testapp.Product](t, ctx, records.Query{Scope: scope, Key: "id"},
			records.Measure{Column: "stock", Of: everyMeasure},
			records.Measure{Column: "price_amount", Unit: "price_currency", Of: []string{"sum"}})

		money := got.Grouped["price_amount"]
		if written(got.Plain["stock"]) != "1 2 2 2" || len(money) != 1 || money[0].Unit != "EUR" || figure(money[0].Sum) != "100" {
			t.Errorf("%s: got %s and %+v", what, written(got.Plain["stock"]), money)
		}
	}
	if _, err := records.Of[testapp.Product]().Totals(ctx, records.Query{Key: "id"},
		[]records.Measure{{Column: "stock", Of: everyMeasure}}, 11); err == nil {
		t.Error("totals without a scope were read")
	}
}

func TestMoneyIsTotalledPerCurrency(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	stored(t, ctx,
		priced("a", 0, 100, "EUR"), priced("b", 0, 250, "EUR"), priced("c", 0, 5, "JPY"),
		priced("d", 0, 1000, "KWD"), priced("e", 0, 2, "KWD"), priced("f", 0, 3, "KWD"), priced("g", 0, 7, "CHF"))

	got := totals[testapp.Product](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "price_amount", Unit: "price_currency", Of: everyMeasure}).Grouped["price_amount"]

	var lines []string
	for _, unit := range got {
		lines = append(lines, unit.Unit+" "+written(unit))
	}
	// The most used first, and by code between equals.
	want := []string{"KWD 3 1005 2 1000", "EUR 2 350 100 250", "CHF 1 7 7 7", "JPY 1 5 5 5"}
	if !slices.Equal(lines, want) {
		t.Errorf("got %q", lines)
	}
}

func TestOnlyAsManyCurrenciesAsAskedFor(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for i := range 12 {
		stored(t, ctx, priced("p"+strconv.Itoa(i), 0, 1, "A"+string(rune('A'+i))+"X"))
	}

	got := totals[testapp.Product](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "price_amount", Unit: "price_currency", Of: []string{"sum"}})

	if len(got.Grouped["price_amount"]) != 11 {
		t.Errorf("got %d currencies", len(got.Grouped["price_amount"]))
	}
}

func TestTotalsOfNothing(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()

	got := totals[testapp.Product](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "stock", Of: everyMeasure},
		records.Measure{Column: "weight", Of: everyMeasure},
		records.Measure{Column: "released_on", Of: []string{"min", "max", "count"}},
		records.Measure{Column: "name", Of: []string{"count"}},
		records.Measure{Column: "price_amount", Unit: "price_currency", Of: everyMeasure})

	for _, column := range []string{"stock", "weight", "released_on", "name"} {
		if written(got.Plain[column]) != "0 - - -" {
			t.Errorf("%s: got %s", column, written(got.Plain[column]))
		}
	}
	if len(got.Grouped["price_amount"]) != 0 {
		t.Errorf("got %+v", got.Grouped)
	}
}

// Decimals keep their digits, and empty values count for nothing.
func TestTotalsOfDecimalsAreExact(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for i, weight := range []string{"0.1", "0.2", "1.1", ""} {
		row := priced("p"+strconv.Itoa(i), 0, 1, "EUR")
		if weight != "" {
			value := numeric.MustParse(weight)
			row.Weight = &value
		}
		stored(t, ctx, row)
	}

	got := totals[testapp.Product](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "weight", Of: everyMeasure}).Plain["weight"]

	smallest, smallestOK := got.Min.(numeric.Decimal)
	largest, largestOK := got.Max.(numeric.Decimal)
	if got.Count != 3 || got.Sum == nil || !got.Sum.Equal(numeric.MustParse("1.4")) || got.Sum.Scale() > 3 ||
		!smallestOK || !smallest.Equal(numeric.MustParse("0.1")) || !largestOK || !largest.Equal(numeric.MustParse("1.1")) {
		t.Errorf("got %s", written(got))
	}
}

func TestTotalsOfFloatsAndDates(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	early := time.Date(2001, 5, 1, 8, 30, 0, 0, time.UTC)
	late := time.Date(2020, 12, 31, 23, 0, 0, 0, time.UTC)
	low, high := 0.1, 0.2
	stored(t, ctx,
		&testapp.Meeting{Name: "a", Ratio: &low, StartsAt: &late, Fee: testapp.Fee{Currency: "EUR"}},
		&testapp.Meeting{Name: "b", Ratio: &high, StartsAt: &early, Fee: testapp.Fee{Currency: "EUR"}},
		&testapp.Meeting{Name: "c", Fee: testapp.Fee{Currency: "EUR"}})
	first, last := date.Of(early), date.Of(late)
	with, without := priced("x", 0, 1, "EUR"), priced("y", 0, 1, "EUR")
	with.ReleasedOn = &first
	stored(t, ctx, with, without, &testapp.Product{
		Name: "z", Status: testapp.Draft, ReleasedOn: &last, Price: testapp.Money{Currency: "EUR"},
	})

	got := totals[testapp.Meeting](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "ratio", Of: everyMeasure},
		records.Measure{Column: "starts_at", Of: []string{"min", "max", "count"}})
	released := totals[testapp.Product](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "released_on", Of: []string{"min", "max", "count"}}).Plain["released_on"]

	if written(got.Plain["ratio"]) != "2 0.3 0.1 0.2" {
		t.Errorf("ratio: got %s", written(got.Plain["ratio"]))
	}
	if written(got.Plain["starts_at"]) != "2 - 2001-05-01T08:30:00Z 2020-12-31T23:00:00Z" {
		t.Errorf("starts_at: got %s", written(got.Plain["starts_at"]))
	}
	if written(released) != "2 - 2001-05-01 2020-12-31" {
		t.Errorf("released_on: got %s", written(released))
	}
}

func TestTotalsRunOneStatementForEachUnit(t *testing.T) {
	t.Parallel()

	var statements []string
	options := testapp.Options(nil)
	options.QueryListener = func(_ context.Context, q db.ExecutedQuery) { statements = append(statements, q.SQL) }
	ctx := laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase).Context()
	stored(t, ctx, priced("a", 1, 1, "EUR"))
	statements = nil

	totals[testapp.Product](t, ctx, records.Query{Scope: records.Everything, Key: "id"},
		records.Measure{Column: "stock", Of: everyMeasure},
		records.Measure{Column: "weight", Of: everyMeasure},
		records.Measure{Column: "name", Of: []string{"count"}},
		records.Measure{Column: "price_amount", Unit: "price_currency", Of: everyMeasure})

	if len(statements) != 2 {
		t.Errorf("got %d statements: %q", len(statements), statements)
	}
}

func TestTotalsWithTheSearchDown(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	shelves(t, s, 1, "acme", "other")
	s.engine.err = errDown

	got := totals[shelf](t, s.Context(), asking(nil), records.Measure{Column: "name", Of: []string{"count"}})

	if got.Plain["name"].Count != 1 || !got.Fallback || len(s.reports()) != 1 {
		t.Errorf("got %+v and the reports %v", got, s.reports())
	}
}
