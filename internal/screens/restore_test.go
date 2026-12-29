package screens_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type hooks struct{}

// traced is a note whose hooks say that they ran.
type traced struct {
	model.Model
	ID        int64
	Title     string
	Body      *string
	Rank      int64
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

func (traced) TableName() string { return "notes" }

func (*traced) Updating(ctx context.Context, _ db.Values) error { return ran(ctx, "updating") }

func (*traced) Deleting(ctx context.Context) error { return ran(ctx, "deleting") }

func ran(ctx context.Context, hook string) error {
	if seen, ok := ctx.Value(hooks{}).(*[]string); ok {
		*seen = append(*seen, hook)
	}

	return nil
}

func row(t *testing.T, ctx context.Context, key string) (testapp.Note, bool) {
	t.Helper()

	note, err := model.Query[testapp.Note]().Find(ctx, key)
	if db.IsNotFound(err) {
		return note, false
	}
	if err != nil {
		t.Fatal(err)
	}

	return note, true
}

func TestDeletingMovesToTheTrashAndRestoringBringsItBack(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, resource.Of[traced]())[0]
	before, _ := row(t, a.ctx, ids.live)
	var seen []string
	ctx := context.WithValue(a.ctx, hooks{}, &seen)

	if err := s.Delete(ctx, ids.live); err != nil {
		t.Fatal(err)
	}
	trashed, ok := row(t, a.ctx, ids.live)
	if !ok || trashed.DeletedAt == nil || !trashed.UpdatedAt.Equal(before.UpdatedAt) || trashed.Title != before.Title {
		t.Fatalf("got %+v, %t", trashed, ok)
	}
	if !slices.Equal(seen, []string{"updating"}) {
		t.Errorf("hooks: got %q", seen)
	}
	if err := s.Delete(ctx, ids.live); answers(err) != http.StatusNotFound {
		t.Errorf("deleting it again: got %v", err)
	}

	if err := s.Restore(ctx, ids.live); err != nil {
		t.Fatal(err)
	}
	back, _ := row(t, a.ctx, ids.live)
	if back.DeletedAt != nil || !back.UpdatedAt.Equal(before.UpdatedAt) || back.Title != before.Title || back.Rank != before.Rank {
		t.Errorf("got %+v", back)
	}
}

func TestDeletingForGoodRunsTheHook(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, resource.Of[traced]())[0]
	var seen []string
	ctx := context.WithValue(a.ctx, hooks{}, &seen)

	if err := s.ForceDelete(ctx, ids.binned); err != nil {
		t.Fatal(err)
	}
	if _, ok := row(t, a.ctx, ids.binned); ok || !slices.Equal(seen, []string{"deleting"}) {
		t.Errorf("still there: %t, hooks: %q", ok, seen)
	}
}

// ruledNotes is notes where one scope applies and some abilities are withheld.
type ruledNotes struct {
	notes
	policy policy.For[testapp.User, testapp.Note]
}

func (r ruledNotes) Policy() policy.Policy { return r.policy }

func anyNote(*testapp.Note) auth.Ability[testapp.User] { return always() }

func everyAbility() policy.For[testapp.User, testapp.Note] {
	return policy.For[testapp.User, testapp.Note]{
		ViewAny: always, View: anyNote, Update: anyNote, Delete: anyNote, Restore: anyNote, ForceDelete: anyNote,
		AllRecords: true,
	}
}

func TestEachOfTheThreeNeedsItsOwnAbility(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		withhold func(*policy.For[testapp.User, testapp.Note])
		refused  string
	}{
		"delete":          {func(p *policy.For[testapp.User, testapp.Note]) { p.Delete = nil }, "delete"},
		"restore":         {func(p *policy.For[testapp.User, testapp.Note]) { p.Restore = nil }, "restore"},
		"delete for good": {func(p *policy.For[testapp.User, testapp.Note]) { p.ForceDelete = nil }, "force delete"},
	} {
		a := start(t)
		ids := fill(t, a)
		p := everyAbility()
		tt.withhold(&p)
		s := build(t, ruledNotes{policy: p}, folders{})[0]

		for what, run := range map[string]func() error{
			"delete":       func() error { return s.Delete(a.ctx, ids.live) },
			"restore":      func() error { return s.Restore(a.ctx, ids.binned) },
			"force delete": func() error { return s.ForceDelete(a.ctx, ids.lantern) },
		} {
			// Force delete needs something in the trash of its own.
			if what == "force delete" {
				note, _ := row(t, a.ctx, ids.lantern)
				if err := model.Update(a.ctx, &note, db.Values{"deleted_at": binnedAt}); err != nil {
					t.Fatal(err)
				}
			}
			err := run()
			if denied := answers(err) == http.StatusForbidden; denied != (what == tt.refused) || !denied && err != nil {
				t.Errorf("without %s, %s: got %v", name, what, err)
			}
		}
	}

	for _, without := range []func(*policy.For[testapp.User, testapp.Note]){
		func(p *policy.For[testapp.User, testapp.Note]) {
			p.View, p.Update, p.Delete, p.ForceDelete = nil, nil, nil, nil
		},
		func(p *policy.For[testapp.User, testapp.Note]) {
			p.View, p.Update, p.Delete, p.Restore = nil, nil, nil, nil
		},
	} {
		p := everyAbility()
		without(&p)
		if got := startupProblems(ruledNotes{policy: p}, false); !strings.Contains(got, "View is missing") {
			t.Errorf("got %q", got)
		}
	}
}

func TestTheTrashStaysWithinTheScope(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	p := everyAbility()
	p.AllRecords = false
	p.Scope = func(_ context.Context, q *model.Builder[testapp.Note]) *model.Builder[testapp.Note] {
		return q.WhereEq("rank", 1)
	}
	s := build(t, ruledNotes{policy: p}, folders{})[0]

	_, err := s.Trashed(a.ctx, ids.binned)
	for what, got := range map[string]error{
		"read": err, "restore": s.Restore(a.ctx, ids.binned), "force delete": s.ForceDelete(a.ctx, ids.binned),
	} {
		if answers(got) != http.StatusNotFound {
			t.Errorf("%s: got %v", what, got)
		}
	}
	if note, ok := row(t, a.ctx, ids.binned); !ok || note.DeletedAt == nil {
		t.Errorf("got %+v, %t", note, ok)
	}
	if got := list(t, a, s, screens.Request{Tab: "trash"}); len(got.Rows) != 0 {
		t.Errorf("list: got %q", rowKeys(got))
	}
}

// A scope that keeps what is in the trash, and only some of the rest.
func TestARecordCantBeRestoredOutOfSight(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	p := everyAbility()
	p.AllRecords = false
	p.Scope = func(_ context.Context, q *model.Builder[testapp.Note]) *model.Builder[testapp.Note] {
		return q.WhereNotNull("deleted_at").OrWhereEq("rank", 1)
	}
	s := build(t, ruledNotes{policy: p}, folders{})[0]

	if err := s.Restore(a.ctx, ids.binned); answers(err) != http.StatusForbidden {
		t.Errorf("got %v", err)
	}
	if note, _ := row(t, a.ctx, ids.binned); note.DeletedAt == nil {
		t.Error("it was restored")
	}
}

func TestOnlyWhatIsInTheTrashCanBeRestoredOrDeletedForGood(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, notes{}, folders{})[0]

	_, err := s.Trashed(a.ctx, ids.live)
	for what, got := range map[string]error{
		"read": err, "restore": s.Restore(a.ctx, ids.live), "force delete": s.ForceDelete(a.ctx, ids.live),
	} {
		if answers(got) != http.StatusNotFound {
			t.Errorf("%s: got %v", what, got)
		}
	}
	if note, ok := row(t, a.ctx, ids.live); !ok || note.DeletedAt != nil {
		t.Errorf("got %+v, %t", note, ok)
	}
}

func TestARecordInTheTrashIsReadAndNotChanged(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, notes{}, folders{})[0]

	record, err := s.Trashed(a.ctx, ids.binned)
	if err != nil {
		t.Fatal(err)
	}
	if record.Title != "Lamp shade" || record.DeletedAt == nil || *record.DeletedAt != "2026-12-01T10:00:00Z" {
		t.Errorf("got %q in the trash since %v", record.Title, record.DeletedAt)
	}
	if record.MayUpdate || record.MayDelete || len(record.Actions) != 0 || !record.MayRestore || !record.MayForceDelete {
		t.Errorf("got %+v", record)
	}
	live, err := s.Record(a.ctx, ids.live)
	if err != nil || live.DeletedAt != nil || !live.MayRestore || live.MayForceDelete {
		t.Errorf("a live one: got %+v, %v", live, err)
	}
}

func TestARecordInUseStaysInTheTrash(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, notes{}, folders{})[0]
	id, err := strconv.ParseInt(ids.binned, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("pins").Insert(a.ctx, db.Values{"note_id": id}); err != nil {
		t.Fatal(err)
	}

	err = s.ForceDelete(a.ctx, ids.binned)

	if answers(err) != http.StatusUnprocessableEntity || !strings.Contains(err.Error(), "Other records use this one, so it can't be deleted.") {
		t.Errorf("got %v", err)
	}
	if note, ok := row(t, a.ctx, ids.binned); !ok || note.DeletedAt == nil {
		t.Errorf("got %+v, %t", note, ok)
	}
}

// uniqueNotes is notes whose titles can't repeat.
type uniqueNotes struct{ notes }

func (uniqueNotes) Form() layout.Node {
	return layout.Stack(field.Text("title").Unique(), field.BelongsTo("folder"), field.Number("rank"))
}

func TestATakenNameInTheTrashSaysSo(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{uniqueNotes{}, folders{}})
	ids := fill(t, app{ctx: w.client.Context()})

	binned := "The title has already been taken, by a record in the trash."
	for title, message := range map[string]string{"Lamp shade": binned, "Lamp": "The title has already been taken."} {
		refusedWith(t, "creating "+title, w.client.PostJSON("/w", map[string]any{"title": title, "rank": "1"}),
			http.StatusUnprocessableEntity, message)
	}
	refusedWith(t, "saving", w.client.PutJSON("/w/"+ids.lantern, w.edited(t, ids.lantern, map[string]any{"title": "Lamp shade"})),
		http.StatusUnprocessableEntity, binned)
	w.client.PutJSON("/w/"+ids.live, w.edited(t, ids.live, nil)).AssertOK()
}

func TestSelectionsInTheTrash(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, notes{}, folders{})[0]

	report, err := s.RestoreBulk(a.ctx, screens.Selection{Keys: []string{ids.binned, ids.live}})
	if err != nil || report.Done != 1 || report.Gone != 1 {
		t.Fatalf("restoring: got %+v, %v", report, err)
	}
	report, err = s.DeleteBulk(a.ctx, screens.Selection{Keys: []string{ids.binned, ids.live}})
	if err != nil || report.Done != 2 {
		t.Fatalf("to the trash: got %+v, %v", report, err)
	}
	if note, ok := row(t, a.ctx, ids.live); !ok || note.DeletedAt == nil {
		t.Errorf("got %+v, %t", note, ok)
	}

	everything := func(tabName string, count int) screens.Selection {
		return screens.Selection{Matching: &screens.Matching{Request: screens.Request{Tab: tabName}, Count: count, Left: count}}
	}
	for what, run := range map[string]func() (screens.Report, error){
		"deleting what matches in the trash": func() (screens.Report, error) { return s.DeleteBulk(a.ctx, everything("trash", 2)) },
		"restoring what matches outside it":  func() (screens.Report, error) { return s.RestoreBulk(a.ctx, everything("all", 1)) },
		"purging what matches outside it":    func() (screens.Report, error) { return s.ForceDeleteBulk(a.ctx, everything("", 1)) },
	} {
		if _, err := run(); answers(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %v", what, err)
		}
	}
	report, err = s.ForceDeleteBulk(a.ctx, everything("trash", 2))
	if err != nil || report.Done != 2 {
		t.Fatalf("for good: got %+v, %v", report, err)
	}
	if n, err := model.Query[testapp.Note]().Count(a.ctx); err != nil || n != 1 {
		t.Errorf("got %d left, %v", n, err)
	}
}

func TestTheTrashTabHoldsWhatIsInIt(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, notes{}, folders{})[0]

	got := list(t, a, s, screens.Request{Tab: "trash"})
	if !slices.Equal(rowKeys(got), []string{ids.binned}) || got.Total == nil || got.Total.N != 1 {
		t.Errorf("list: got %q of %v", rowKeys(got), got.Total)
	}
	totals, _, err := s.Totals(a.ctx, screens.Request{Tab: "trash"})
	if err != nil || len(totals["rank"]) != 1 || *totals["rank"][0].Values[0].Value != "4" {
		t.Errorf("totals: got %+v, %v", totals["rank"], err)
	}
	if counts, err := s.TabCounts(a.ctx); err != nil || len(counts) != 1 {
		t.Errorf("counts: got %v, %v", counts, err)
	}

	p := everyAbility()
	p.Delete, p.Restore, p.ForceDelete = nil, nil, nil
	none := build(t, ruledNotes{policy: p}, folders{})[0]
	if got := list(t, a, none, screens.Request{Tab: "trash"}); len(got.Rows) != 2 {
		t.Errorf("with no trash to see: got %q", rowKeys(got))
	}
}

func TestAnApplicationsActionsDontRunInTheTrash(t *testing.T) {
	t.Parallel()

	b, sent := serveBulk(t, []resource.Resource{acting{ran: new(atomic.Int64)}, folders{}})
	fill(t, app{ctx: b.client.Context()})
	sent.selection = screens.Selection{Matching: &screens.Matching{Request: screens.Request{Tab: "trash"}, Count: 1, Left: 1}}

	if res := b.client.PostJSON("/bulk/tick", map[string]any{}); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

func TestWithoutATrashDeletingIsForGood(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, unkept{}, folders{})[0]

	if err := s.Delete(a.ctx, ids.live); err != nil {
		t.Fatal(err)
	}
	if _, ok := row(t, a.ctx, ids.live); ok {
		t.Error("it is still there")
	}
	_, err := s.Trashed(a.ctx, ids.binned)
	for what, got := range map[string]error{
		"read": err, "restore": s.Restore(a.ctx, ids.binned), "force delete": s.ForceDelete(a.ctx, ids.binned),
	} {
		if answers(got) != http.StatusNotFound {
			t.Errorf("%s: got %v", what, got)
		}
	}
}

type restoring struct{ notes }

func (restoring) Actions() []action.Action {
	nothing := func(context.Context, *testapp.Note, action.Input) (action.Result, error) { return action.Result{}, nil }

	return []action.Action{action.Each("restore", nothing), action.Each("force-delete", nothing)}
}

type binTab struct{ notes }

func (binTab) Tabs() []tab.Tab {
	return []tab.Tab{tab.All().Label("Notes"), tab.Where("trash", keepAll)}
}

func keepAll(_ context.Context, q *model.Builder[testapp.Note]) *model.Builder[testapp.Note] {
	return q
}

func TestTheTrashKeepsItsNames(t *testing.T) {
	t.Parallel()

	for what, tt := range map[string]struct {
		resource resource.Resource
		want     []string
	}{
		"actions": {restoring{}, []string{`Actions: "restore" is the panel's own.`, `Actions: "force-delete" is the panel's own.`}},
		"a tab":   {binTab{}, []string{`Tabs: "trash" is the panel's own.`}},
	} {
		got := startupProblems(tt.resource, true)
		for _, want := range tt.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q doesn't say %q", what, got, want)
			}
		}
	}
}

// Undo is offered on a record that is still live, so a rule that reads when it
// was deleted is asked as if that were now.
func TestRestoreIsAskedAboutALiveRecordAsIfItWereInTheTrash(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	p := everyAbility()
	p.Restore = func(n *testapp.Note) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error {
			return auth.Allow(time.Since(*n.DeletedAt) < 30*24*time.Hour)
		}
	}
	s := build(t, ruledNotes{policy: p}, folders{})[0]

	got, err := s.Record(a.ctx, ids.live)
	if err != nil || !got.MayRestore || got.DeletedAt != nil {
		t.Errorf("got may restore %v, deleted %v, %v", got.MayRestore, got.DeletedAt, err)
	}
}

func TestARecordHasNoPageInATrashNobodyCanSee(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	p := everyAbility()
	p.Delete, p.Restore, p.ForceDelete = nil, nil, nil
	s := build(t, ruledNotes{policy: p}, folders{})[0]

	if _, err := s.Trashed(a.ctx, ids.binned); answers(err) != http.StatusNotFound {
		t.Errorf("got %v", err)
	}
}

func TestTwoPeopleInTheTrash(t *testing.T) {
	t.Parallel()

	a := start(t)
	s := build(t, ruledNotes{policy: everyAbility()}, folders{})[0]

	for i := range 20 {
		note := &testapp.Note{Title: "Note " + strconv.Itoa(i), DeletedAt: &binnedAt}
		create(t, a, note)
		key := strconv.FormatInt(note.ID, 10)

		var restored, purged error
		var wg sync.WaitGroup
		wg.Go(func() { restored = s.Restore(db.Concurrent(a.ctx), key) })
		wg.Go(func() { purged = s.ForceDelete(db.Concurrent(a.ctx), key) })
		wg.Wait()

		left, there := row(t, a.ctx, key)
		switch {
		case restored == nil && answers(purged) == http.StatusNotFound:
			if !there || left.DeletedAt != nil {
				t.Fatalf("restored, and the row is there %v, %+v", there, left)
			}
		case purged == nil && answers(restored) == http.StatusNotFound:
			if there {
				t.Fatal("deleted for good, and the row is there")
			}
		default:
			t.Fatalf("restore: %v; delete for good: %v", restored, purged)
		}
	}
}
