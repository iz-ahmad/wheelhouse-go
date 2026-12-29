package records_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// pagedThrough is every key of a list, two at a time, in the list's order.
func pagedThrough[T any](t *testing.T, ctx context.Context, q records.Query) []any {
	t.Helper()

	var keys []any
	for number := 1; ; number++ {
		q.Page = pagination.Page{Number: number, Size: 2}
		page, err := records.Of[T]().List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range page.Records {
			keys = append(keys, field(record, "ID"))
		}
		if !page.More {
			return keys
		}
	}
}

func TestOrderedFollowsTheList(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	day := func(d int) *date.Date {
		on := date.Of(time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC))

		return &on
	}
	for i, product := range []testapp.Product{
		{Name: "b", ReleasedOn: day(2)}, {Name: "a"}, {Name: "b", ReleasedOn: day(1)},
		{Name: "c", ReleasedOn: day(2)}, {Name: "a", ReleasedOn: day(3)}, {Name: "d"}, {Name: "b"},
	} {
		product.Stock = int64(i % 3)
		if err := model.Create(ctx, &product); err != nil {
			t.Fatal(err)
		}
	}

	for _, sort := range []string{"id", "name", "released_on", "stock", "created_at"} {
		for _, desc := range []bool{false, true} {
			q := records.Query{Scope: records.Everything, Columns: []string{"name"}, Sort: sort, Key: "id", Desc: desc}
			got, err := records.Of[testapp.Product]().Ordered(ctx, q, 100)
			if err != nil {
				t.Fatal(err)
			}
			if want := pagedThrough[testapp.Product](t, ctx, q); !slices.Equal(got, want) || len(got) != 7 {
				t.Errorf("%s, desc %v: got %v, the list has %v", sort, desc, got, want)
			}
		}
	}
}

func TestOrderedStaysInTheScope(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	own := shelves(t, s, 1, "acme one", "acme two", "other")
	theirs := shelves(t, s, 2, "acme theirs")
	s.engine.keys = []string{theirs[0], own[0]}
	two := func(query any) any { return query.(*model.Builder[shelf]).Where("name", "!=", "acme two") }

	for name, q := range map[string]records.Query{
		"a scope":         {Scope: ownTeam},
		"a tab":           {Scope: ownTeam, Narrow: two},
		"a filter":        {Scope: ownTeam, Matches: []records.Match{{Column: "name", In: []any{"acme one", "acme theirs"}}}},
		"a search":        {Scope: ownTeam, Search: "acme", SearchIn: []string{"name"}},
		"a search engine": {Scope: unionScope, Search: "acme", SearchIn: []string{"name"}, Engine: "meilisearch"},
	} {
		q.Key, q.Sort, q.Columns = "id", "name", []string{"name"}
		got, err := records.Of[shelf]().Ordered(s.Context(), q, 100)
		if err != nil {
			t.Fatal(err)
		}
		if want := pagedThrough[shelf](t, s.Context(), q); !slices.Equal(got, want) || len(want) == 0 {
			t.Errorf("%s: got %v, the list has %v", name, got, want)
		}
	}
	if _, err := records.Of[shelf]().Ordered(s.Context(), records.Query{Sort: "id", Key: "id"}, 10); err == nil {
		t.Error("keys were read without a scope")
	}
}

func TestOrderedStopsAtItsLimit(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	own := shelves(t, s, 1, "a", "b", "c")

	got, err := records.Of[shelf]().Ordered(s.Context(), records.Query{Scope: ownTeam, Sort: "name", Key: "id", Desc: true}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || keyText(got[0]) != own[2] {
		t.Errorf("got %v", got)
	}
}

func TestOrderedNeedsTheEngine(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	shelves(t, s, 1, "acme")
	s.engine.err = errDown

	if keys, err := records.Of[shelf]().Ordered(s.Context(), asking(nil), 10); !errors.Is(err, records.ErrSearchDown) || keys != nil {
		t.Errorf("got %v, %v", keys, err)
	}
}

func keyText(key any) string { return strconv.FormatInt(key.(int64), 10) }
