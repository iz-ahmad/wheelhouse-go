package screens_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	recordspkg "github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type folders struct{ resource.Base[testapp.Folder] }

type notes struct{ resource.Base[testapp.Note] }

func (notes) Table() []column.Column {
	return []column.Column{column.Text("title").Searchable().Editable(), column.Text("folder.name"), column.Number("rank").Sum()}
}

func (notes) Form() layout.Node {
	return layout.Stack(field.Text("title"), field.BelongsTo("folder"), field.Number("rank"))
}

func (notes) Detail() layout.Node { return column.Text("folder.name") }

func (notes) Filters() []filter.Filter { return []filter.Filter{filter.BelongsTo("folder")} }

func (notes) Tabs() []tab.Tab { return []tab.Tab{tab.All()} }

type unkept struct{ resource.Base[testapp.Note] }

func (unkept) Meta() resource.Meta { return resource.Meta{NoTrash: true} }

type drawer struct {
	live, lantern, binned string
	attic, cellar         string
}

var binnedAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// shelve makes a lamp in the attic, a lantern in a cellar that is in the trash,
// and a lamp shade that is in the trash itself.
func fill(t *testing.T, a app) drawer {
	t.Helper()

	attic, cellar := &testapp.Folder{Name: "Attic"}, &testapp.Folder{Name: "Cellar"}
	create(t, a, attic, cellar)
	lamp := &testapp.Note{Title: "Lamp", FolderID: &attic.ID, Rank: 1}
	lantern := &testapp.Note{Title: "Lantern", FolderID: &cellar.ID, Rank: 2}
	shade := &testapp.Note{Title: "Lamp shade", FolderID: &attic.ID, Rank: 4}
	create(t, a, lamp, lantern, shade)
	if err := model.Update(a.ctx, shade, db.Values{"deleted_at": binnedAt}); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(a.ctx, cellar, db.Values{"deleted_at": binnedAt}); err != nil {
		t.Fatal(err)
	}
	key := func(id int64) string { return strconv.FormatInt(id, 10) }

	return drawer{live: key(lamp.ID), lantern: key(lantern.ID), binned: key(shade.ID), attic: key(attic.ID), cellar: key(cellar.ID)}
}

// answers is the status an error answers with, or 0.
func answers(err error) int {
	var coded interface{ StatusCode() int }
	if errors.As(err, &coded) {
		return coded.StatusCode()
	}

	return 0
}

func rowKeys(l screens.List) []string {
	var out []string
	for _, row := range l.Rows {
		out = append(out, row.Key)
	}
	slices.Sort(out)

	return out
}

func labels(options []screens.Option) []string {
	var out []string
	for _, o := range options {
		out = append(out, o.Label)
	}

	return out
}

func TestATrashedRecordIsNowhere(t *testing.T) {
	t.Parallel()

	a := start(t)
	ids := fill(t, a)
	s := build(t, notes{}, folders{})[0]
	live := []string{ids.live, ids.lantern}
	slices.Sort(live)

	got := list(t, a, s, screens.Request{})
	if !slices.Equal(rowKeys(got), live) || got.Total == nil || got.Total.N != 2 {
		t.Errorf("list: got %q of %v", rowKeys(got), got.Total)
	}
	if got := list(t, a, s, screens.Request{Search: "shade"}); len(got.Rows) != 0 {
		t.Errorf("search: got %q", rowKeys(got))
	}
	counts, err := s.TabCounts(a.ctx)
	if err != nil || counts["all"].N != 2 {
		t.Errorf("tab counts: got %v, %v", counts, err)
	}
	menu, err := s.Source.Count(a.ctx, recordspkg.Query{Scope: s.Visible(a.ctx)})
	if err != nil || menu.N != 2 {
		t.Errorf("menu count: got %v, %v", menu, err)
	}
	totals, _, err := s.Totals(a.ctx, screens.Request{})
	if err != nil || len(totals["rank"]) != 1 || totals["rank"][0].Values[0].Value == nil || *totals["rank"][0].Values[0].Value != "3" {
		t.Errorf("totals: got %+v, %v", totals["rank"], err)
	}
	hits, _, err := s.Find(a.ctx, "La")
	if err != nil || len(hits) != 2 {
		t.Errorf("global search: got %v, %v", hits, err)
	}
	if _, err := s.Record(a.ctx, ids.binned); answers(err) != http.StatusNotFound {
		t.Errorf("record: got %v", err)
	}
	for what, read := range map[string]func() ([]screens.Option, bool, error){
		"picker": func() ([]screens.Option, bool, error) { return s.Options(a.ctx, "folder", "") },
		"filter": func() ([]screens.Option, bool, error) { return s.FilterOptions(a.ctx, "folder", "") },
	} {
		options, _, err := read()
		if err != nil || !slices.Equal(labels(options), []string{"Attic"}) {
			t.Errorf("%s: got %q, %v", what, labels(options), err)
		}
	}
}

func TestATrashedRecordCantBeChanged(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{notes{}, folders{}})
	ids := fill(t, app{ctx: w.client.Context()})

	for what, status := range map[string]int{
		"put":    w.client.PutJSON("/w/"+ids.binned, map[string]any{"title": "New", "rank": 1}).Status,
		"patch":  w.client.PatchJSON("/w/"+ids.binned, map[string]any{"field": "title", "values": map[string]string{"title": "New"}, "was": map[string]string{"title": "Lamp shade"}}).Status,
		"delete": w.client.DeleteJSON("/w/"+ids.binned, nil).Status,
		"read":   w.client.GetJSON("/w/" + ids.binned).Status,
	} {
		if status != http.StatusNotFound {
			t.Errorf("%s: got %d", what, status)
		}
	}
	note := found[testapp.Note](t, w, ids.binned)
	if note.Title != "Lamp shade" || note.DeletedAt == nil || !note.DeletedAt.Equal(binnedAt) {
		t.Errorf("got %q, %v", note.Title, note.DeletedAt)
	}
}

func TestALabelStillNamesATrashedRecord(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{notes{}, folders{}})
	a := app{ctx: w.client.Context()}
	ids := fill(t, a)
	s := w.screen

	record := w.record(t, ids.lantern)
	if got := record.Values["folder"]; got.Label != "Cellar" || got.Hidden {
		t.Errorf("form: got %+v", got)
	}
	if got := record.Cells["folder.name"]; got.Value == nil || *got.Value != "Cellar" {
		t.Errorf("detail page: got %+v", got)
	}
	rows := list(t, a, s, screens.Request{Search: "Lantern"}).Rows
	if len(rows) != 1 || rows[0].Cells["folder.name"].Value == nil || *rows[0].Cells["folder.name"].Value != "Cellar" {
		t.Errorf("list: got %+v", rows)
	}
}

func TestAnEditKeepsATrashedChoiceButNoneCanBeChosen(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{notes{}, folders{}})
	ids := fill(t, app{ctx: w.client.Context()})

	res := w.client.PutJSON("/w/"+ids.lantern, w.edited(t, ids.lantern, map[string]any{"title": "Old lantern"}))
	if res.Status != http.StatusOK {
		t.Fatalf("keeping it: got %d %s", res.Status, res.Body)
	}
	if note := found[testapp.Note](t, w, ids.lantern); note.Title != "Old lantern" || note.FolderID == nil || strconv.FormatInt(*note.FolderID, 10) != ids.cellar {
		t.Errorf("got %q in %v", note.Title, note.FolderID)
	}
	res = w.client.PutJSON("/w/"+ids.live, w.edited(t, ids.live, map[string]any{"folder": ids.cellar}))
	if res.Status != http.StatusUnprocessableEntity {
		t.Errorf("choosing it: got %d %s", res.Status, res.Body)
	}
}

func TestActionsLeaveTheTrashAlone(t *testing.T) {
	t.Parallel()

	b, sent := serveBulk(t, []resource.Resource{notes{}, folders{}})
	ids := fill(t, app{ctx: b.client.Context()})

	sent.selection = screens.Selection{Keys: []string{ids.binned}}
	res := b.client.PostJSON("/delete", map[string]any{})
	if got := decode[screens.Report](t, res); got.Done != 0 || got.Gone != 1 {
		t.Errorf("deleting: got %+v", got)
	}
	if note := found[testapp.Note](t, b.writes, ids.binned); note.DeletedAt == nil {
		t.Errorf("it is no longer in the trash")
	}
	sent.selection = screens.Selection{Matching: &screens.Matching{Count: 3, Left: 3}}
	res = b.client.PostJSON("/delete", map[string]any{})
	if res.Status != http.StatusConflict {
		t.Errorf("a count that holds the trash: got %d %s", res.Status, res.Body)
	}
}

// acting is notes with an action that counts its runs.
type acting struct {
	notes
	ran *atomic.Int64
}

func (a acting) Actions() []action.Action {
	return []action.Action{action.Each("tick", func(context.Context, *testapp.Note, action.Input) (action.Result, error) {
		a.ran.Add(1)

		return action.Result{}, nil
	})}
}

func TestAnActionCantRunOnATrashedRecord(t *testing.T) {
	t.Parallel()

	var one, many atomic.Int64
	single := serveActions(t, []resource.Resource{acting{ran: &one}, folders{}})
	ids := fill(t, app{ctx: single.client.Context()})
	if got, body := single.run("tick", ids.binned, map[string]any{}); got != http.StatusNotFound || one.Load() != 0 {
		t.Errorf("one: got %d %s, ran %d times", got, body, one.Load())
	}

	b, sent := serveBulk(t, []resource.Resource{acting{ran: &many}, folders{}})
	ids = fill(t, app{ctx: b.client.Context()})
	sent.selection = screens.Selection{Keys: []string{ids.binned, ids.live}}
	res := b.client.PostJSON("/bulk/tick", map[string]any{})
	if got := decode[screens.Report](t, res); got.Done != 1 || got.Gone != 1 || many.Load() != 1 {
		t.Errorf("many: got %+v, ran %d times", got, many.Load())
	}
}

func TestNoTrashListsEverything(t *testing.T) {
	t.Parallel()

	a := start(t)
	fill(t, a)
	s := build(t, unkept{}, folders{})[0]

	if s.Trash {
		t.Error("it has a trash")
	}
	if got := list(t, a, s, screens.Request{}); len(got.Rows) != 3 {
		t.Errorf("got %d rows", len(got.Rows))
	}
}

type oddlyDated struct {
	model.Model
	ID        int64
	Title     string
	DeletedAt *string
}

func (oddlyDated) TableName() string { return "notes" }

func TestOnlyATimeCalledDeletedAtGivesAScreenATrash(t *testing.T) {
	t.Parallel()

	built := build(t, resource.Of[testapp.Note](), resource.Of[oddlyDated](), resource.Of[testapp.Category]())

	for i, want := range []bool{true, false, false} {
		if built[i].Trash != want {
			t.Errorf("%s: got %t", built[i].Slug, built[i].Trash)
		}
	}
}
