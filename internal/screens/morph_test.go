package screens_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type shownVideos struct{ resource.Base[testapp.Video] }

func (shownVideos) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Video]{ViewAny: anyone, Scope: func(_ context.Context, q *model.Builder[testapp.Video]) *model.Builder[testapp.Video] {
		return q.Where("title", "!=", "hidden")
	}}
}

type refusedPosts struct{ resource.Base[testapp.Post] }

func (refusedPosts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Post]{ViewAny: nobody, AllRecords: true}
}

func attachments() []resource.Resource {
	return []resource.Resource{resource.Of[testapp.Attachment](), shownVideos{}, resource.Of[testapp.Deployment](), refusedPosts{}}
}

func formNames(s *screens.Screen) []string {
	var names []string
	if s.Form != nil {
		for _, f := range s.Form.Fields {
			names = append(names, f.Name)
		}
	}

	return names
}

func columnNames(s *screens.Screen) []string {
	var names []string
	for _, c := range s.Columns {
		names = append(names, c.Name)
	}

	return names
}

func TestAMorphToIsOneDerivedField(t *testing.T) {
	t.Parallel()

	s := build(t, attachments()...)[0]

	if got := formNames(s); !slices.Equal(got, []string{"name", "attachable"}) {
		t.Errorf("form %v", got)
	}
	f := s.Form.Fields[1]
	if f.Kind != spec.MorphField || f.Label != "Attachable" {
		t.Errorf("field %+v", f)
	}
	var targets []string
	for _, target := range f.Targets {
		targets = append(targets, target.Name+":"+target.Of.Slug)
	}
	if want := []string{"video:videos", "deployment:deployments", "post:posts"}; !slices.Equal(targets, want) {
		t.Errorf("targets %v, want %v", targets, want)
	}
	if got := columnNames(s); !slices.Contains(got, "attachable") || slices.Contains(got, "attachable_type") || slices.Contains(got, "attachable_id") {
		t.Errorf("columns %v", got)
	}

	alone := build(t, resource.Of[testapp.Attachment]())[0]
	if got := formNames(alone); !slices.Equal(got, []string{"name"}) {
		t.Errorf("with nothing to point at: form %v", got)
	}
	if got := columnNames(alone); slices.Contains(got, "attachable") {
		t.Errorf("with nothing to point at: columns %v", got)
	}
	if !strings.Contains(alone.CreateOff, "attachable_id") {
		t.Errorf("CreateOff %q", alone.CreateOff)
	}
}

type morphForm struct {
	resource.Base[testapp.Attachment]
	fields []layout.Node
}

func (m morphForm) Form() layout.Node {
	return layout.Stack(append([]layout.Node{field.Text("name")}, m.fields...)...)
}

func TestEveryMistakeInAMorphFieldSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		fields []layout.Node
		want   []string
	}{
		"no relationship": {[]layout.Node{field.MorphTo("attachible")}, []string{`"attachible"`, `"attachable"`}},
		"another kind":    {[]layout.Node{field.MorphTo("name")}, []string{"name"}},
		"its key too":     {[]layout.Node{field.MorphTo("attachable"), field.Number("attachable_id")}, []string{"used twice"}},
		"its type before": {[]layout.Node{field.Text("attachable_type"), field.MorphTo("attachable")}, []string{"used twice"}},
		"options":         {[]layout.Node{field.MorphTo("attachable").Unique()}, []string{"Unique", "Remove it"}},
		"a default":       {[]layout.Node{field.MorphTo("attachable").Default("videos:1")}, []string{"Default", "Remove it"}},
		"read by a condition": {[]layout.Node{field.MorphTo("attachable"), field.Text("name2").VisibleWhen(cond.Eq("attachable", "x"))},
			[]string{"attachable"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			refusedTogether(t, []resource.Resource{morphForm{fields: tt.fields}, resource.Of[testapp.Video]()}, tt.want...)
		})
	}
	refused(t, morphForm{fields: []layout.Node{field.MorphTo("attachable")}}, "attachable", "testapp.Attachable", "Config.Resources")
}

func TestAMorphFieldOffersWhatTheUserMayView(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.Video{Title: "clip"}, &testapp.Video{Title: "hidden"})
	s := build(t, attachments()...)[0]

	var types []string
	offered, err := s.Form.Fields[1].Types(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, of := range offered {
		types = append(types, of.Slug)
	}
	if want := []string{"videos", "deployments"}; !slices.Equal(types, want) {
		t.Errorf("types %v, want %v", types, want)
	}

	options, _, err := s.MorphOptions(a.ctx, "attachable", "videos", "")
	if err != nil || len(options) != 1 || options[0].Label != "clip" {
		t.Errorf("got %+v %v", options, err)
	}
	for name, asked := range map[string][2]string{
		"an unknown type": {"attachable", "users"},
		"no such field":   {"subject", "videos"},
		"no type":         {"attachable", ""},
		"a refused type":  {"attachable", "posts"},
		"not a morph one": {"name", "videos"},
	} {
		_, _, err := s.MorphOptions(a.ctx, asked[0], asked[1], "")
		var status interface{ StatusCode() int }
		if !errors.As(err, &status) || status.StatusCode() != 404 && status.StatusCode() != 403 {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAMorphFieldTakesARecordTheUserMaySee(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, attachments())
	a := app{ctx: w.client.Context()}
	clip, hidden := &testapp.Video{Title: "clip"}, &testapp.Video{Title: "hidden"}
	create(t, a, clip, hidden)
	gone := date.Now(a.ctx)
	live, binned := &testapp.Deployment{EnvironmentID: 1, Name: "build"}, &testapp.Deployment{EnvironmentID: 1, Name: "old", DeletedAt: &gone}
	create(t, a, live, binned)
	at := func(slug string, id int64) string { return slug + ":" + strconv.FormatInt(id, 10) }

	for name, value := range map[string]any{
		"a hidden target":  at("videos", hidden.ID),
		"a trashed target": at("deployments", binned.ID),
		"no such record":   at("videos", 999999),
		"a forged key":     "videos:x",
		"a refused type":   "posts:1",
		"an unknown type":  "users:1",
		"a morph name":     at("video", clip.ID),
		"no type":          "7",
		"nothing":          "",
		"a number":         7,
	} {
		res := w.client.PostJSON("/w", map[string]any{"name": "a", "attachable": value})
		if res.Status != 422 || !strings.Contains(res.Body, "attachable") {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
	}
	if n := counted[testapp.Attachment](t, w); n != 0 {
		t.Fatalf("made %d", n)
	}

	res := w.client.PostJSON("/w", map[string]any{"name": "a", "attachable": at("videos", clip.ID)})
	if res.Status != 200 {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	key := decode[map[string]string](t, res)["key"]
	if made := found[testapp.Attachment](t, w, key); made.AttachableType != "video" || made.AttachableID != clip.ID {
		t.Errorf("made %+v", made)
	}
	if got := w.record(t, key).Values["attachable"]; got.Value == nil || *got.Value != at("videos", clip.ID) || got.Label != "clip" || got.Hidden {
		t.Errorf("read %+v", got)
	}

	res = w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"attachable": at("deployments", live.ID)}))
	if res.Status != 200 {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	if saved := found[testapp.Attachment](t, w, key); saved.AttachableType != "deployment" || saved.AttachableID != live.ID {
		t.Errorf("saved %+v", saved)
	}

	// What it points at already stays, though it can't be picked.
	if _, err := model.Query[testapp.Attachment]().Where("id", "=", key).Update(a.ctx, map[string]any{"attachable_type": "video", "attachable_id": hidden.ID}); err != nil {
		t.Fatal(err)
	}
	if got := w.record(t, key).Values["attachable"]; !got.Hidden || got.Label != "" {
		t.Errorf("read %+v", got)
	}
	res = w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"name": "renamed"}))
	if res.Status != 200 {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	if saved := found[testapp.Attachment](t, w, key); saved.Name != "renamed" || saved.AttachableID != hidden.ID || saved.AttachableType != "video" {
		t.Errorf("saved %+v", saved)
	}
}

func TestAMorphColumnNamesItsTargetWithOneQueryAType(t *testing.T) {
	t.Parallel()

	a := start(t)
	clip, hidden := &testapp.Video{Title: "clip"}, &testapp.Video{Title: "hidden"}
	create(t, a, clip, hidden)
	gone := date.Now(a.ctx)
	built := &testapp.Deployment{EnvironmentID: 1, Name: "build", DeletedAt: &gone}
	create(t, a, built)
	add := func(name, kind string, id int64) {
		create(t, a, &testapp.Attachment{Name: name, AttachableType: kind, AttachableID: id})
	}
	add("a", "video", clip.ID)
	add("b", "deployment", built.ID)
	s := build(t, attachments()...)[0]
	count := func() int {
		*a.sql = nil
		list(t, a, s, screens.Request{Sort: "name"})

		return len(*a.sql)
	}
	few := count()

	add("c", "video", hidden.ID)
	add("d", "post", 1)
	add("e", "nothing", 1)
	add("f", "video", 999999)
	for i := range 12 {
		add("g"+strconv.Itoa(i), "video", clip.ID)
	}

	got := values(list(t, a, s, screens.Request{Sort: "name"}), "attachable")[:6]
	// One in the trash is still named, as a belongs_to is.
	if want := []string{"clip", "build", "-", "-", "-", "-"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if many := count(); many != few {
		t.Errorf("two rows took %d statements and eighteen %d:\n%s", few, many, strings.Join(*a.sql, "\n"))
	}
	if rows := exported(t, a, s, screens.Export{Request: screens.Request{Sort: "name"}, Columns: []string{"attachable"}}); !slices.Equal(down(rows, 0)[:3], []string{"clip", "build", ""}) {
		t.Errorf("exported %v", rows[:4])
	}
}

func TestATableUnderAMorphParentFillsTheField(t *testing.T) {
	t.Parallel()

	built := build(t, resource.Of[testapp.Video](), resource.Of[testapp.Attachment]())
	table := tableOf(t, built[0], "attachments")
	if !table.Creates || !slices.Equal(table.Fixed, []string{"attachable"}) || table.KeyField != "" || !slices.Contains(table.Hidden, "attachable") {
		t.Errorf("got %+v", table)
	}

	w := serveWrites(t, []resource.Resource{resource.Of[testapp.Attachment](), resource.Of[testapp.Video](), resource.Of[testapp.Deployment]()})
	a := app{ctx: w.client.Context()}
	clip := &testapp.Video{Title: "clip"}
	create(t, a, clip)
	live := &testapp.Deployment{EnvironmentID: 1, Name: "build"}
	create(t, a, live)

	res := w.client.PostJSON("/w?via=videos/attachments/"+strconv.FormatInt(clip.ID, 10),
		map[string]any{"name": "a", "attachable": "deployments:" + strconv.FormatInt(live.ID, 10), "attachable_type": "deployment", "attachable_id": live.ID})
	if res.Status != 200 {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	if made := found[testapp.Attachment](t, w, decode[map[string]string](t, res)["key"]); made.AttachableType != "video" || made.AttachableID != clip.ID {
		t.Errorf("made %+v", made)
	}
}

type attachmentPage struct {
	resource.Base[testapp.Attachment]
}

func (attachmentPage) Detail() layout.Node {
	return layout.Stack(column.Text("name"), column.Text("attachable"))
}

func TestADetailPageNamesAMorphTarget(t *testing.T) {
	t.Parallel()

	a := start(t)
	clip := &testapp.Video{Title: "clip"}
	create(t, a, clip)
	attached := &testapp.Attachment{Name: "a", AttachableType: "video", AttachableID: clip.ID}
	create(t, a, attached)

	got, err := build(t, attachmentPage{}, shownVideos{})[0].Record(a.ctx, strconv.FormatInt(attached.ID, 10))
	if err != nil {
		t.Fatal(err)
	}

	if value := got.Cells["attachable"].Value; value == nil || *value != "clip" {
		t.Errorf("got %+v", got.Cells["attachable"])
	}
}

func TestAnOptionalMorphFieldCanBeLeftOrCleared(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{resource.Of[testapp.Reminder](), resource.Of[testapp.Video]()})
	a := app{ctx: w.client.Context()}
	clip := &testapp.Video{Title: "clip"}
	create(t, a, clip)
	picked := "videos:" + strconv.FormatInt(clip.ID, 10)
	about := func(key string) (string, int64) {
		t.Helper()
		made := found[testapp.Reminder](t, w, key)
		if made.SubjectType == nil || made.SubjectID == nil {
			if made.SubjectType != nil || made.SubjectID != nil {
				t.Errorf("half set: %+v", made)
			}

			return "", 0
		}

		return *made.SubjectType, *made.SubjectID
	}

	for name, value := range map[string]any{"empty": "", "null": nil} {
		res := w.client.PostJSON("/w", map[string]any{"body": name, "subject": value})
		if res.Status != 200 {
			t.Fatalf("%s: got %d %s", name, res.Status, res.Body)
		}
		key := decode[map[string]string](t, res)["key"]
		if kind, id := about(key); kind != "" || id != 0 {
			t.Errorf("%s: made %q %d", name, kind, id)
		}

		for _, change := range []any{picked, value} {
			res = w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"subject": change}))
			if res.Status != 200 {
				t.Fatalf("%s: got %d %s", name, res.Status, res.Body)
			}
		}
		if kind, id := about(key); kind != "" || id != 0 {
			t.Errorf("%s: kept %q %d", name, kind, id)
		}
	}
}
