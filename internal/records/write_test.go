package records_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestFindStaysInTheScope(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	mine, theirs := testapp.Category{TeamID: 1, Name: "mine"}, testapp.Category{TeamID: 2, Name: "theirs"}
	for _, c := range []*testapp.Category{&mine, &theirs} {
		if err := model.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	source := records.Of[testapp.Category]()
	team := func(q any) any { return q.(*model.Builder[testapp.Category]).WhereEq("team_id", 1) }
	key := strconv.FormatInt(mine.ID, 10)

	for _, lock := range []bool{false, true} {
		found, err := source.Find(ctx, team, key, lock)
		if err != nil || found.(*testapp.Category).Name != "mine" || found.(*testapp.Category).TeamID != 1 {
			t.Errorf("got %+v, %v", found, err)
		}
	}
	for _, key := range []string{strconv.FormatInt(theirs.ID, 10), "abc", "", "1.0", "999999", "99999999999999999999"} {
		if _, err := source.Find(ctx, team, key, false); !db.IsNotFound(err) {
			t.Errorf("%q: got %v, want not found", key, err)
		}
	}
	if found, err := source.Find(ctx, nil, key, false); err == nil || db.IsNotFound(err) {
		t.Errorf("without a scope: got %v, %v", found, err)
	}
}

func TestFindLocksTheRow(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var seen []string
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, strings.ToLower(q.SQL))
		}
	}))
	ctx := client.Context()
	category := testapp.Category{TeamID: 1, Name: "x"}
	if err := model.Create(ctx, &category); err != nil {
		t.Fatal(err)
	}
	locked := func(lock bool) bool {
		mu.Lock()
		seen = nil
		mu.Unlock()
		err := db.Transaction(ctx, func(ctx context.Context) error {
			_, err := records.Of[testapp.Category]().Find(ctx, records.Everything, strconv.FormatInt(category.ID, 10), lock)

			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()

		return slices.ContainsFunc(seen, func(sql string) bool { return strings.Contains(sql, "for update") })
	}

	if want := db.From(ctx).Dialect() != db.SQLite; locked(true) != want {
		t.Errorf("locking: got %v, in %v", !want, seen)
	}
	if locked(false) {
		t.Error("a plain read locked the row")
	}
}

func TestAZeroValueBeatsTheDatabasesDefault(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	source := records.Of[testapp.Widget]()

	plain := source.New().(*testapp.Widget)
	plain.Name = "plain"
	if err := source.Create(ctx, plain, nil); err != nil {
		t.Fatal(err)
	}
	if !plain.Active || plain.Rank != 7 {
		t.Errorf("the defaults weren't read back: %+v", plain)
	}

	off := source.New().(*testapp.Widget)
	off.Name = "off"
	if err := source.Create(ctx, off, db.Values{"active": false, "rank": int64(0)}); err != nil {
		t.Fatal(err)
	}
	stored, err := model.Find[testapp.Widget](ctx, off.ID)
	if err != nil || stored.Active || stored.Rank != 0 || off.Active || off.Rank != 0 {
		t.Errorf("got %+v and %+v, %v", stored, off, err)
	}
}

func TestWritesRunHooksAndEvents(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var happened []string
	note := func(what string) {
		mu.Lock()
		defer mu.Unlock()
		happened = append(happened, what)
	}
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Listeners = append(o.Listeners,
			laravel.Listen(func(context.Context, model.Created[testapp.Gadget]) error { note("created"); return nil }),
			laravel.Listen(func(context.Context, model.Updated[testapp.Gadget]) error { note("updated"); return nil }),
			laravel.Listen(func(context.Context, model.Deleted[testapp.Gadget]) error { note("deleted"); return nil }),
		)
	}))
	ctx := client.Context()
	source := records.Of[testapp.Gadget]()

	gadget := source.New().(*testapp.Gadget)
	gadget.Name = "keep"
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := source.Create(ctx, gadget, nil); err != nil {
			return err
		}
		if len(happened) != 0 {
			t.Errorf("before the commit: %v", happened)
		}

		return nil
	})
	if err != nil || gadget.Trail != "creating" || !slices.Equal(happened, []string{"created"}) {
		t.Fatalf("got %+v, %v, %v", gadget, happened, err)
	}

	if err := source.Update(ctx, gadget, db.Values{"name": "keep"}); err != nil || len(happened) != 1 {
		t.Errorf("nothing changed: got %v, %v", happened, err)
	}
	if err := source.Update(ctx, gadget, db.Values{"name": "kept"}); err != nil || gadget.Trail != "creating updating" {
		t.Errorf("got %+v, %v", gadget, err)
	}

	gadget.Name = "keep"
	if err := source.Delete(ctx, gadget); err == nil {
		t.Error("the hook's refusal was lost")
	}
	gadget.Name = "kept"
	if err := source.Delete(ctx, gadget); err != nil {
		t.Fatal(err)
	}
	if err := source.Delete(ctx, gadget); !db.IsNotFound(err) {
		t.Errorf("twice: got %v", err)
	}
	if want := []string{"created", "updated", "deleted"}; !slices.Equal(happened, want) {
		t.Errorf("got %v, want %v", happened, want)
	}
}

func TestAWriteOfAnotherModelIsRefused(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	source := records.Of[testapp.Widget]()

	for name, err := range map[string]error{
		"create": source.Create(ctx, &testapp.Gadget{}, nil),
		"update": source.Update(ctx, &testapp.Gadget{ID: 1}, db.Values{"name": "x"}),
		"delete": source.Delete(ctx, nil),
	} {
		if err == nil {
			t.Errorf("%s: nothing was refused", name)
		}
	}
}
