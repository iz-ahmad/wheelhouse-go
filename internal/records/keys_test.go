package records_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"uuid"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func field(record any, name string) any {
	return reflect.ValueOf(record).Elem().FieldByName(name).Interface()
}

// walk reads every key, size at a time, each part resuming after the last.
func walk[T any](t *testing.T, ctx context.Context, q records.Query, size int) []any {
	t.Helper()

	var keys []any
	var after any
	for range 100 {
		page, err := records.Of[T]().Keys(ctx, q, after, size)
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range page {
			after = field(record, "ID")
			keys = append(keys, after)
		}
		if len(page) < size {
			return keys
		}
	}
	t.Fatalf("it never ends: %v", keys)

	return nil
}

func once[T any](t *testing.T, ctx context.Context, made []T) {
	t.Helper()

	var want []any
	for i := range made {
		if err := model.Create(ctx, &made[i]); err != nil {
			t.Fatal(err)
		}
		want = append(want, field(&made[i], "ID"))
	}
	got := walk[T](t, ctx, records.Query{Scope: records.Everything, Key: "id"}, 3)
	seen := map[any]int{}
	for _, key := range got {
		seen[key]++
	}
	for _, key := range want {
		if seen[key] != 1 {
			t.Errorf("%T: key %v came %d times in %v", made, key, seen[key], got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%T: got %d keys, want %d", made, len(got), len(want))
	}
}

func TestKeysResumeWithoutGapsOrRepeats(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	var numbers []testapp.Category
	var uuids []testapp.Device
	for range 10 {
		numbers = append(numbers, testapp.Category{Name: "c"})
		uuids = append(uuids, testapp.Device{ID: uuid.New(), Name: "d"})
	}
	var texts []testapp.Code
	for _, key := range []string{"a", "B", "a b", "é", "10", "9", "Z", "a2", "_"} {
		texts = append(texts, testapp.Code{ID: key, Name: "code"})
	}

	once(t, ctx, numbers)
	once(t, ctx, uuids)
	once(t, ctx, texts)
}

func listedKeys(t *testing.T, ctx context.Context, q records.Query) []any {
	t.Helper()

	var keys []any
	for number := 1; ; number++ {
		q.Page = pagination.Page{Number: number, Size: 2}
		page, err := records.Of[shelf]().List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range page.Records {
			keys = append(keys, field(record, "ID"))
		}
		if !page.More {
			slices.SortFunc(keys, func(a, b any) int { return int(a.(int64) - b.(int64)) })

			return keys
		}
	}
}

func TestKeysAreTheListsRecords(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	own := shelves(t, s, 1, "acme one", "acme two", "other", "acme three", "acme hidden")
	theirs := shelves(t, s, 2, "acme theirs")
	s.engine.keys = []string{theirs[0], own[3], own[0], own[4]}
	visible := func(query any) any {
		return query.(*model.Builder[shelf]).Where("name", "!=", "acme hidden")
	}

	for name, scope := range map[string]records.Scope{"an OrWhere": ownTeam, "a union": unionScope} {
		for what, q := range map[string]records.Query{
			"everything":      {Scope: scope},
			"a tab":           {Scope: scope, Narrow: visible},
			"a filter":        {Scope: scope, Matches: []records.Match{{Column: "name", In: []any{"acme two", "other"}}}},
			"a search":        {Scope: scope, Search: "acme", SearchIn: []string{"name"}},
			"a search engine": {Scope: scope, Search: "acme", SearchIn: []string{"name"}, Engine: "meilisearch"},
			"all of them":     {Scope: scope, Narrow: visible, Search: "acme", SearchIn: []string{"name"}, Engine: "meilisearch"},
		} {
			q.Key, q.Sort, q.Columns = "id", "name", []string{"name"}
			got, want := walk[shelf](t, s.Context(), q, 2), listedKeys(t, s.Context(), q)
			if !slices.Equal(got, want) || len(want) == 0 {
				t.Errorf("%s, %s: got %v, the list has %v", name, what, got, want)
			}
			count, err := records.Of[shelf]().Matching(s.Context(), q)
			if err != nil || count.N != len(want) {
				t.Errorf("%s, %s: counted %v, %v, want %v", name, what, count, err, len(want))
			}
		}
	}
}

func TestKeysStopWhenTheSearchIsDown(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	shelves(t, s, 1, "acme")
	s.engine.err = errDown
	q := asking(nil)

	if keys, err := records.Of[shelf]().Keys(s.Context(), q, nil, 10); !errors.Is(err, records.ErrSearchDown) || keys != nil {
		t.Errorf("got %v, %v", keys, err)
	}
	if count, err := records.Of[shelf]().Matching(s.Context(), q); !errors.Is(err, records.ErrSearchDown) || count.N != 0 {
		t.Errorf("got %v, %v", count, err)
	}
}
