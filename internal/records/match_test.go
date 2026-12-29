package records_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

type narrowing = func(*model.Builder[testapp.Category]) *model.Builder[testapp.Category]

func narrow(change narrowing) records.Scope {
	return func(query any) any { return change(query.(*model.Builder[testapp.Category])) }
}

func listed(t *testing.T, ctx context.Context, q records.Query) ([]string, int) {
	t.Helper()

	q.Columns, q.Sort, q.Key, q.Page = []string{"name"}, "name", "id", pagination.Page{Number: 1, Size: 50}
	page, err := records.Of[testapp.Category]().List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, record := range page.Records {
		names = append(names, record.(*testapp.Category).Name)
	}

	return names, page.Total.N
}

func TestATabStaysInsideTheScope(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()

	for name, tt := range map[string]struct {
		change narrowing
		want   []string
	}{
		"or": {func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereEq("name", "0").OrWhereEq("name", "3")
		}, []string{"0"}},
		"a new query": {func(*model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return model.Query[testapp.Category]().OrWhereEq("team_id", 2)
		}, nil},
		"unchanged": {func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] { return q }, []string{"0", "1", "2"}},
	} {
		names, total := listed(t, ctx, records.Query{Scope: team, Narrow: narrow(tt.change)})
		for _, other := range []string{"3", "4"} {
			if slices.Contains(names, other) {
				t.Errorf("%s: it lists another team's record %s", name, other)
			}
		}
		if tt.want != nil && !slices.Equal(names, tt.want) {
			t.Errorf("%s: got %v, want %v", name, names, tt.want)
		}
		count, err := records.Of[testapp.Category]().Count(ctx, records.Query{Scope: team, Narrow: narrow(tt.change)})
		if err != nil || count.N != total || count.N > 3 {
			t.Errorf("%s: counted %v, listed %v, %v", name, count, total, err)
		}
	}
}

type shopping = func(*model.Builder[testapp.Product]) *model.Builder[testapp.Product]

func shop(change shopping) records.Scope {
	return func(query any) any { return change(query.(*model.Builder[testapp.Product])) }
}

func TestAScopeThatJoinsCanStillBeMatchedAndSorted(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	of := categoryKeys(t, ctx)
	for name, category := range map[string]*int64{"a": new(of["0"]), "b": new(of["0"]), "c": new(of["3"])} {
		p := testapp.Product{Name: name, CategoryID: category, Price: testapp.Money{Currency: "EUR"}}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	products := keyed(t, ctx, func(p testapp.Product) (string, int64) { return p.Name, p.ID })
	every := []any{products["a"], products["b"], products["c"]}
	first, last := slices.Min([]int64{products["a"], products["b"], products["c"]}), slices.Max([]int64{products["a"], products["b"], products["c"]})
	// The joined tables have an id, a name and a description column too.
	joined := shop(func(q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return q.Join("categories", "categories.id", "=", "products.category_id").
			Join("products as twins", "twins.id", "=", "products.id").
			Where("categories.team_id", "=", 1)
	})

	for name, match := range map[string]records.Match{
		"keys":  {Column: "id", In: every},
		"from":  {Column: "id", From: first},
		"to":    {Column: "id", To: last},
		"below": {Column: "id", Before: last + 1},
	} {
		page, err := records.Of[testapp.Product]().List(ctx, records.Query{
			Scope: joined, Matches: []records.Match{match}, Columns: []string{"name"}, Sort: "description", Key: "id",
			Page: pagination.Page{Number: 1, Size: 50},
		})
		if err != nil || len(page.Records) != 2 {
			t.Errorf("%s: %d records, %v", name, len(page.Records), err)
		}
	}
}

// keyed is the key of each record of a model, by its name.
func keyed[T any](t *testing.T, ctx context.Context, name func(T) (string, int64)) map[string]int64 {
	t.Helper()

	all, err := model.Query[T]().Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]int64{}
	for _, record := range all {
		n, key := name(record)
		keys[n] = key
	}

	return keys
}

func categoryKeys(t *testing.T, ctx context.Context) map[string]int64 {
	t.Helper()

	return keyed(t, ctx, func(c testapp.Category) (string, int64) { return c.Name, c.ID })
}

// both is the categories of one condition and, by union, those of another.
func both(column string, first, second any) narrowing {
	return func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		return q.WhereEq(column, first).Union(model.Query[testapp.Category]().WhereEq(column, second))
	}
}

func TestEveryConditionAppliesToAScopeWithAUnion(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	source := records.Of[testapp.Category]()
	scope := narrow(both("name", "0", "3"))

	for name, tt := range map[string]struct {
		query records.Query
		want  []string
	}{
		"alone":         {records.Query{Scope: scope}, []string{"0", "3"}},
		"with a match":  {records.Query{Scope: scope, Matches: []records.Match{{Column: "name", In: []any{"3", "4"}}}}, []string{"3"}},
		"with a search": {records.Query{Scope: scope, Search: "4", SearchIn: []string{"name"}}, nil},
		"with a tab": {records.Query{Scope: scope, Narrow: narrow(func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereEq("team_id", 2)
		})}, []string{"3"}},
	} {
		names, total := listed(t, ctx, tt.query)
		if !slices.Equal(names, tt.want) || total != len(tt.want) {
			t.Errorf("%s: got %v of %d, want %v", name, names, total, tt.want)
		}
	}

	of := categoryKeys(t, ctx)
	found, err := source.Find(ctx, scope, strconv.FormatInt(of["3"], 10), false)
	if err != nil || found.(*testapp.Category).Name != "3" {
		t.Errorf("a record of the union: %+v, %v", found, err)
	}
	if found, err := source.Find(ctx, scope, strconv.FormatInt(of["2"], 10), false); err == nil {
		t.Errorf("a record outside the union was found: %+v", found)
	}
	got, err := source.ByKeys(ctx, scope, "id", []string{"name"}, []any{of["2"], of["3"]})
	if err != nil || len(got) != 1 || got[0].(*testapp.Category).Name != "3" {
		t.Errorf("by keys: %+v, %v", got, err)
	}
}

func TestATabWithAUnionStaysInsideTheScope(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	tab := narrow(func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		return q.WhereEq("name", "0").Union(model.Query[testapp.Category]().WhereEq("team_id", 2))
	})

	names, total := listed(t, ctx, records.Query{Scope: team, Narrow: tab})
	if !slices.Equal(names, []string{"0"}) || total != 1 {
		t.Errorf("got %v of %d", names, total)
	}
	count, err := records.Of[testapp.Category]().Count(ctx, records.Query{Scope: team, Narrow: tab})
	if err != nil || count.N != 1 {
		t.Errorf("counted %v, %v", count, err)
	}
}

func TestATabThatReturnsNilIsAnError(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	nothing := func(any) any { return nil }
	want := "tab for testapp.Category: its query returned nil: return the query it was given"

	_, err := records.Of[testapp.Category]().Count(ctx, records.Query{Scope: records.Everything, Narrow: nothing})
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("count: %v", err)
	}
	_, err = records.Of[testapp.Category]().List(ctx, records.Query{
		Scope: records.Everything, Narrow: nothing, Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 10},
	})
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("list: %v", err)
	}
}

func TestATabsOrderIsDropped(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	names, _ := listed(t, ctx, records.Query{Scope: team, Narrow: narrow(func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		return q.OrderByDesc("name")
	})})

	if !slices.Equal(names, []string{"0", "1", "2"}) {
		t.Errorf("got %v", names)
	}
}

func meetings(t *testing.T, made ...testapp.Meeting) func(matches ...records.Match) []string {
	t.Helper()

	ctx := testapp.New(t, nil).Context()
	for i := range made {
		made[i].Name = strconv.Itoa(i)
		if err := model.Create(ctx, &made[i]); err != nil {
			t.Fatal(err)
		}
	}

	return func(matches ...records.Match) []string {
		t.Helper()

		page, err := records.Of[testapp.Meeting]().List(ctx, records.Query{
			Scope: records.Everything, Matches: matches, Columns: []string{"name"}, Sort: "id", Key: "id",
			Page: pagination.Page{Number: 1, Size: 50},
		})
		if err != nil {
			t.Errorf("%+v: %v", matches, err)

			return nil
		}
		var names []string
		for _, record := range page.Records {
			names = append(names, record.(*testapp.Meeting).Name)
		}

		return names
	}
}

func TestANumberBeyondTheColumnIsCompared(t *testing.T) {
	t.Parallel()

	find := meetings(t, testapp.Meeting{Seats: 5})
	high, low := int64(99999999999), int64(-99999999999)

	for name, tt := range map[string]struct {
		match records.Match
		found bool
	}{
		"up to a huge number":     {records.Match{Column: "seats", To: high}, true},
		"from a huge number":      {records.Match{Column: "seats", From: high}, false},
		"from a huge negative":    {records.Match{Column: "seats", From: low}, true},
		"up to a huge negative":   {records.Match{Column: "seats", To: low}, false},
		"between two huge limits": {records.Match{Column: "seats", From: low, To: high}, true},
		"one of huge numbers":     {records.Match{Column: "seats", In: []any{high, low}}, false},
		"one of them is its own":  {records.Match{Column: "seats", In: []any{high, int64(5)}}, true},
	} {
		if got := len(find(tt.match)) == 1; got != tt.found {
			t.Errorf("%s: found %v", name, got)
		}
	}
}

func TestARangeOfMoments(t *testing.T) {
	t.Parallel()

	ten := time.Date(2026, 3, 8, 10, 0, 0, 0, time.UTC)
	eleven, noon := ten.Add(time.Hour), ten.Add(2*time.Hour)
	find := meetings(t, testapp.Meeting{StartsAt: &ten}, testapp.Meeting{StartsAt: &eleven}, testapp.Meeting{StartsAt: &noon}, testapp.Meeting{})

	if got := find(records.Match{Column: "starts_at", From: ten, Before: noon}); !slices.Equal(got, []string{"0", "1"}) {
		t.Errorf("got %v", got)
	}
}

func TestAnEmptyValueIsInNoRange(t *testing.T) {
	t.Parallel()

	find := meetings(t, testapp.Meeting{Deposit: new(int64(3))}, testapp.Meeting{})

	for _, match := range []records.Match{
		{Column: "deposit", From: int64(0)},
		{Column: "deposit", To: int64(1000)},
		{Column: "deposit", Before: int64(1000)},
		{Column: "deposit", In: []any{int64(3)}},
	} {
		if got := find(match); !slices.Equal(got, []string{"0"}) {
			t.Errorf("%+v: got %v", match, got)
		}
	}
}

func TestMatchesSearchAndTabAllHold(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	names, total := listed(t, ctx, records.Query{
		Scope: records.Everything,
		Narrow: narrow(func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereIn("name", []any{"1", "3"})
		}),
		Matches:  []records.Match{{Column: "team_id", In: []any{int64(1)}}},
		Search:   "1",
		SearchIn: []string{"name"},
	})

	if !slices.Equal(names, []string{"1"}) || total != 1 {
		t.Errorf("got %v of %d", names, total)
	}
}
