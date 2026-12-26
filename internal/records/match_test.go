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

	return names, *page.Total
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
		count, err := records.Of[testapp.Category]().Count(ctx, team, narrow(tt.change))
		if err != nil || count != total || count > 3 {
			t.Errorf("%s: counted %d, listed %d, %v", name, count, total, err)
		}
	}
}

func TestATabThatReturnsNilIsAnError(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	nothing := func(any) any { return nil }
	want := "tab for testapp.Category: its query returned nil: return the query it was given"

	_, err := records.Of[testapp.Category]().Count(ctx, records.Everything, nothing)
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
