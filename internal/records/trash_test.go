package records_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

var thrownAway = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// noted is two notes and, between them, one in the trash.
func noted(t *testing.T) (context.Context, map[string]int64) {
	t.Helper()

	ctx := testapp.New(t, nil).Context()
	ids := map[string]int64{}
	for i, title := range []string{"kept", "binned", "other"} {
		n := testapp.Note{Title: title, Rank: int64(i)}
		if err := model.Create(ctx, &n); err != nil {
			t.Fatal(err)
		}
		if title == "binned" {
			if err := model.Update(ctx, &n, db.Values{"deleted_at": thrownAway}); err != nil {
				t.Fatal(err)
			}
		}
		ids[title] = n.ID
	}

	return ctx, ids
}

// seen is the titles each read of a source finds.
func seen(t *testing.T, ctx context.Context, source records.Source, scope, narrow records.Scope, ids map[string]int64) map[string][]string {
	t.Helper()

	titles := func(found []any) []string {
		out := []string{}
		for _, record := range found {
			out = append(out, record.(*testapp.Note).Title)
		}
		slices.Sort(out)

		return out
	}
	q := records.Query{Scope: scope, Narrow: narrow, Columns: []string{"title"}, Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 10}}
	out := map[string][]string{}

	page, err := source.List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	out["list"] = titles(page.Records)

	keys, err := source.Keys(ctx, q, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	out["keys"] = titled(keys, ids)

	all := []any{ids["kept"], ids["binned"], ids["other"]}
	if narrow == nil {
		found, err := source.ByKeys(ctx, scope, "id", []string{"title"}, all)
		if err != nil {
			t.Fatal(err)
		}
		out["by keys"] = titles(found)

		one := []string{}
		for _, title := range []string{"binned", "kept", "other"} {
			record, err := source.Find(ctx, scope, strconv.FormatInt(ids[title], 10), false)
			var missing interface{ StatusCode() int }
			switch {
			case errors.As(err, &missing) && missing.StatusCode() == 404:
			case err != nil:
				t.Fatal(err)
			default:
				one = append(one, record.(*testapp.Note).Title)
			}
		}
		out["find"] = one
	}

	for what, count := range map[string]func() (int, error){
		"count": func() (int, error) {
			got, err := source.Count(ctx, records.Query{Scope: scope, Narrow: narrow})

			return got.N, err
		},
		"matching": func() (int, error) {
			got, err := source.Matching(ctx, q)

			return got.N, err
		},
		"totals": func() (int, error) {
			sums, err := source.Totals(ctx, q, []records.Measure{{Column: "rank", Of: []string{"count"}}}, 11)

			return int(sums.Plain["rank"].Count), err
		},
	} {
		n, err := count()
		if err != nil {
			t.Fatal(err)
		}
		if n != len(out["list"]) {
			t.Errorf("%s: got %d, want %d", what, n, len(out["list"]))
		}
	}

	return out
}

// titled names the records Keys read, which hold their key and nothing else.
func titled(keys []any, ids map[string]int64) []string {
	out := []string{}
	for _, record := range keys {
		for title, id := range ids {
			if record.(*testapp.Note).ID == id {
				out = append(out, title)
			}
		}
	}
	slices.Sort(out)

	return out
}

func TestWhatIsInTheTrashIsLeftOutOfEveryRead(t *testing.T) {
	t.Parallel()

	ctx, ids := noted(t)
	all := records.Of[testapp.Note]()
	kept := all.Kept("deleted_at")

	for name, tt := range map[string]struct {
		source records.Source
		want   []string
	}{
		"kept":       {kept, []string{"kept", "other"}},
		"the trash":  {kept.Trash(), []string{"binned"}},
		"with trash": {kept.WithTrash(), []string{"binned", "kept", "other"}},
		"no trash":   {all, []string{"binned", "kept", "other"}},
		"labels":     {all.WithTrash(), []string{"binned", "kept", "other"}},
	} {
		for read, got := range seen(t, ctx, tt.source, records.Everything, nil, ids) {
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s, %s: got %q, want %q", name, read, got, tt.want)
			}
		}
	}
}

func TestAScopeCantBringATrashedRecordBack(t *testing.T) {
	t.Parallel()

	ctx, ids := noted(t)
	kept := records.Of[testapp.Note]().Kept("deleted_at")
	either := func(one, other string) records.Scope {
		return func(q any) any {
			return q.(*model.Builder[testapp.Note]).WhereEq("id", ids[one]).OrWhereEq("id", ids[other])
		}
	}
	joined := func(one, other string) records.Scope {
		return func(q any) any {
			return q.(*model.Builder[testapp.Note]).WhereEq("id", ids[one]).
				Union(model.Query[testapp.Note]().WhereEq("id", ids[other]))
		}
	}

	for name, tt := range map[string]struct {
		source        records.Source
		scope, narrow records.Scope
		want          string
	}{
		"an or in the scope":   {kept, either("kept", "binned"), nil, "kept"},
		"an or in a tab":       {kept, records.Everything, either("kept", "binned"), "kept"},
		"a union in the scope": {kept, joined("kept", "binned"), nil, "kept"},
		"a union in a tab":     {kept, records.Everything, joined("kept", "binned"), "kept"},
		"an or in the trash":   {kept.Trash(), either("kept", "binned"), nil, "binned"},
		"a union in the trash": {kept.Trash(), joined("kept", "binned"), nil, "binned"},
	} {
		for read, got := range seen(t, ctx, tt.source, tt.scope, tt.narrow, ids) {
			if !slices.Equal(got, []string{tt.want}) {
				t.Errorf("%s, %s: got %q, want %q", name, read, got, tt.want)
			}
		}
	}
}

// Deleting from a source without a trash would delete for good.
func TestASourceWithoutATrashHasNothingToPutInOne(t *testing.T) {
	t.Parallel()

	ctx, ids := noted(t)
	all := records.Of[testapp.Note]()

	if _, err := all.Trash().Count(ctx, records.Query{Scope: records.Everything}); err == nil {
		t.Error("its trash was read")
	}
	record, err := all.Find(ctx, records.Everything, strconv.FormatInt(ids["kept"], 10), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := all.SetDeleted(ctx, record, &thrownAway); err == nil {
		t.Error("a record was moved to a trash it doesn't have")
	}
}

func TestMovingToTheTrashWritesOnlyDeletedAt(t *testing.T) {
	t.Parallel()

	ctx, ids := noted(t)
	kept := records.Of[testapp.Note]().Kept("deleted_at")
	before := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	note, err := model.Query[testapp.Note]().Find(ctx, ids["kept"])
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &note, db.Values{"updated_at": before}); err != nil {
		t.Fatal(err)
	}

	for _, at := range []*time.Time{&thrownAway, nil} {
		record, err := kept.WithTrash().Find(ctx, records.Everything, strconv.FormatInt(ids["kept"], 10), false)
		if err != nil {
			t.Fatal(err)
		}
		if err := kept.SetDeleted(ctx, record, at); err != nil {
			t.Fatal(err)
		}
		got, err := model.Query[testapp.Note]().Find(ctx, ids["kept"])
		if err != nil {
			t.Fatal(err)
		}
		if (got.DeletedAt == nil) != (at == nil) || at != nil && !got.DeletedAt.Equal(*at) {
			t.Errorf("deleted_at: got %v, want %v", got.DeletedAt, at)
		}
		if !got.UpdatedAt.Equal(before) {
			t.Errorf("updated_at changed to %v", got.UpdatedAt)
		}
	}
}

// A joined table may have a deleted_at of its own.
func TestAScopeThatJoinsAnotherTrashStillReads(t *testing.T) {
	t.Parallel()

	ctx, ids := noted(t)
	foldered := func(q any) any {
		return q.(*model.Builder[testapp.Note]).LeftJoin("folders", "folders.id", "=", "folder_id")
	}

	for read, got := range seen(t, ctx, records.Of[testapp.Note]().Kept("deleted_at"), foldered, nil, ids) {
		if !slices.Equal(got, []string{"kept", "other"}) {
			t.Errorf("%s: got %q", read, got)
		}
	}
}

type nulledNote struct {
	model.Model
	ID        int64
	Title     string
	Rank      int64
	DeletedAt sql.NullTime
}

func (nulledNote) TableName() string { return "notes" }

func TestASQLNullTimeGoesToTheTrashAndBack(t *testing.T) {
	t.Parallel()

	ctx, ids := noted(t)
	kept := records.Of[nulledNote]().Kept("deleted_at")

	for _, step := range []struct {
		at   *time.Time
		want int
	}{{&thrownAway, 1}, {nil, 2}} {
		record, err := kept.WithTrash().Find(ctx, records.Everything, strconv.FormatInt(ids["kept"], 10), false)
		if err != nil {
			t.Fatal(err)
		}
		if err := kept.SetDeleted(ctx, record, step.at); err != nil {
			t.Fatal(err)
		}
		if got, err := kept.Count(ctx, records.Query{Scope: records.Everything}); err != nil || got.N != step.want {
			t.Errorf("got %v, %v, want %v left", got, err, step.want)
		}
	}
}

// tagged is a note that a search engine keeps an index of.
type tagged struct {
	model.Model
	ID        int64
	Title     string `search:"text"`
	DeletedAt *time.Time
}

func (tagged) TableName() string { return "notes" }

// An index still holds what was moved to the trash.
func TestAnEngineCantBringATrashedRecordBack(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	ctx := s.Context()
	for _, title := range []string{"lamp one", "lamp two"} {
		n := testapp.Note{Title: title}
		if err := model.Create(ctx, &n); err != nil {
			t.Fatal(err)
		}
		s.engine.keys = append(s.engine.keys, strconv.FormatInt(n.ID, 10))
		if title == "lamp two" {
			if err := model.Update(ctx, &n, db.Values{"deleted_at": thrownAway}); err != nil {
				t.Fatal(err)
			}
		}
	}
	source := records.Of[tagged]().Kept("deleted_at")

	for _, ranked := range []bool{true, false} {
		q := records.Query{
			Scope: records.Everything, Columns: []string{"title"}, Search: "lamp", SearchIn: []string{"title"},
			Engine: "meilisearch", ByRank: ranked, Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 10},
		}
		page, err := source.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		n, err := source.Matching(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Records) != 1 || page.Records[0].(*tagged).Title != "lamp one" || n.N != 1 {
			t.Errorf("ranked %t: got %d records and %d matching", ranked, len(page.Records), n.N)
		}
	}
	if len(s.engine.asked) == 0 {
		t.Error("the engine was never asked")
	}
}
