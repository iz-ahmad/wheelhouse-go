package wheelhouse_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// hushed is a note whose body the application keeps out of its JSON.
type hushed struct {
	model.Model
	ID        int64
	Title     string
	Body      *string `json:"-"`
	Rank      int64
	DeletedAt *time.Time
}

func (hushed) TableName() string { return "notes" }

// guardedNotes is notes that only Ana may change, of a rank below ten.
type guardedNotes struct{ resource.Base[hushed] }

func (guardedNotes) Meta() resource.Meta { return resource.Meta{Slug: "notes", Label: "Notes"} }

func (guardedNotes) Table() []column.Column { return []column.Column{column.Text("title")} }

func (guardedNotes) Form() layout.Node { return field.Text("title") }

func (guardedNotes) Policy() policy.Policy {
	anyone := func() auth.Ability[testapp.User] { return func(context.Context, *testapp.User) error { return nil } }
	ana := func(*hushed) auth.Ability[testapp.User] {
		return func(_ context.Context, user *testapp.User) error { return auth.Allow(user.Name == "Ana") }
	}

	return policy.For[testapp.User, hushed]{
		ViewAny: anyone,
		View:    func(*hushed) auth.Ability[testapp.User] { return anyone() },
		Delete:  ana, Restore: ana, ForceDelete: ana,
		Scope: func(_ context.Context, q *model.Builder[hushed]) *model.Builder[hushed] {
			return q.Where("rank", "<", 10)
		},
	}
}

const notesAt = "/admin/api/v1/resources/notes"

type notePanel struct {
	*laraveltest.Client
	as func(string) *laraveltest.Client
}

func noted(t testing.TB, with ...laraveltest.Option) notePanel {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(_ context.Context, user *testapp.User) error { return auth.Allow(user.Name != "Outsider") }
		cfg.Resources = []resource.Resource{guardedNotes{}, teamCategories{}}
	}), with...)
	as := func(name string) *laraveltest.Client {
		user := testapp.User{Name: name, Email: strings.ToLower(name) + "@example.com"}
		if err := model.Create(client.Context(), &user); err != nil {
			t.Fatal(err)
		}

		return client.NewBrowser().ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
	}

	return notePanel{client, as}
}

// note makes a note, in the trash when binned is set, and returns its key.
func (p notePanel) note(t testing.TB, title string, rank int64, binned bool) string {
	t.Helper()

	body := "kept-from-json"
	n := hushed{Title: title, Body: &body, Rank: rank}
	if binned {
		at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		n.DeletedAt = &at
	}
	if err := model.Create(p.Context(), &n); err != nil {
		t.Fatal(err)
	}

	return strconv.FormatInt(n.ID, 10)
}

func (p notePanel) stored(t testing.TB) (live, binned int) {
	t.Helper()

	all, err := model.Query[hushed]().Get(p.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range all {
		if n.DeletedAt == nil {
			live++
		} else {
			binned++
		}
	}

	return live, binned
}

func TestTheTrashOverTheAPI(t *testing.T) {
	t.Parallel()

	panel := noted(t)
	ana := panel.as("Ana")
	key := panel.note(t, "Lamp", 1, false)
	record, trashed := notesAt+"/records/"+key, notesAt+"/trash/"+key

	described := get[api.Resource](t, ana, "/resources/notes")
	if !described.Trash || !described.CanRestore || !described.CanForceDelete || len(described.Tabs) != 2 ||
		described.Tabs[0] != (api.Tab{Name: "all", Label: "All"}) || described.Tabs[1] != (api.Tab{Name: "trash", Label: "Trash"}) {
		t.Fatalf("got %+v", described)
	}
	if live := get[api.RecordDetail](t, ana, "/resources/notes/records/"+key); !live.CanRestore || live.CanForceDelete || live.DeletedAt != nil {
		t.Errorf("live: got %+v", live)
	}

	ana.DeleteJSON(record).AssertStatus(http.StatusNoContent)
	ana.GetJSON(record).AssertStatus(http.StatusNotFound)
	if list := get[api.Records](t, ana, "/resources/notes/records?tab=trash"); len(list.Data) != 1 || list.Tab != "trash" {
		t.Errorf("trash: got %+v", list)
	}
	if list := get[api.Records](t, ana, "/resources/notes/records?tab=all"); len(list.Data) != 0 {
		t.Errorf("all: got %+v", list)
	}
	detail := get[api.RecordDetail](t, ana, "/resources/notes/trash/"+key)
	if detail.Title != "Lamp" || detail.DeletedAt == nil || !detail.CanRestore || !detail.CanForceDelete || detail.CanUpdate || detail.CanDelete {
		t.Errorf("trashed: got %+v", detail)
	}
	if body := ana.GetJSON(trashed).Body; strings.Contains(body, "kept-from-json") {
		t.Errorf("a hidden column is answered: %s", body)
	}

	ana.PostJSON(trashed+"/restore", nil).AssertStatus(http.StatusNoContent)
	ana.GetJSON(record).AssertOK()
	ana.GetJSON(trashed).AssertStatus(http.StatusNotFound)

	ana.DeleteJSON(record).AssertStatus(http.StatusNoContent)
	ana.DeleteJSON(trashed).AssertStatus(http.StatusNoContent)
	if live, binned := panel.stored(t); live != 0 || binned != 0 {
		t.Errorf("got %d and %d", live, binned)
	}

	keys := []string{panel.note(t, "Chair", 1, true), panel.note(t, "Desk", 1, true)}
	ana.PostJSON(notesAt+"/actions/restore/selection", map[string]any{"_keys": keys[:1]}).AssertOK()
	ana.PostJSON(notesAt+"/actions/force-delete/selection", map[string]any{
		"_matching": map[string]any{"tab": "trash", "count": 1, "left": 1},
	}).AssertOK()
	if live, binned := panel.stored(t); live != 1 || binned != 0 {
		t.Errorf("after the selections: got %d and %d", live, binned)
	}
}

func TestTheTrashIsRefusedLikeEverythingElse(t *testing.T) {
	t.Parallel()

	panel := noted(t)
	ana, ben := panel.as("Ana"), panel.as("Ben")
	mine := notesAt + "/trash/" + panel.note(t, "Lamp", 1, true)
	hidden := notesAt + "/trash/" + panel.note(t, "Safe", 99, true)
	guest := panel.NewBrowser().WithHeader("Sec-Fetch-Site", "same-origin")
	outsider := panel.as("Outsider")
	keys := map[string]any{"_keys": []string{"1"}}

	for what, tt := range map[string]struct {
		res    *webtest.Response
		status int
	}{
		"a guest reads":             {guest.GetJSON(mine), http.StatusUnauthorized},
		"a guest restores":          {guest.PostJSON(mine+"/restore", nil), http.StatusUnauthorized},
		"a guest deletes":           {guest.DeleteJSON(mine), http.StatusUnauthorized},
		"an outsider reads":         {outsider.GetJSON(mine), http.StatusForbidden},
		"an outsider restores":      {outsider.PostJSON(mine+"/restore", nil), http.StatusForbidden},
		"an outsider deletes":       {outsider.DeleteJSON(mine), http.StatusForbidden},
		"a viewer restores":         {ben.PostJSON(mine+"/restore", nil), http.StatusForbidden},
		"a viewer deletes":          {ben.DeleteJSON(mine), http.StatusForbidden},
		"reading outside the scope": {ana.GetJSON(hidden), http.StatusNotFound},
		"restoring outside it":      {ana.PostJSON(hidden+"/restore", nil), http.StatusNotFound},
		"deleting outside it":       {ana.DeleteJSON(hidden), http.StatusNotFound},
		"another site restores":     {ana.WithHeader("Sec-Fetch-Site", "cross-site").PostJSON(mine+"/restore", nil), http.StatusForbidden},
		"another site deletes":      {ana.WithHeader("Sec-Fetch-Site", "cross-site").DeleteJSON(mine), http.StatusForbidden},
		"no trash to read":          {ana.GetJSON("/admin/api/v1/resources/categories/trash/1"), http.StatusNotFound},
		"no trash to restore from":  {ana.PostJSON("/admin/api/v1/resources/categories/actions/restore/selection", keys), http.StatusNotFound},
		"no trash to empty":         {ana.PostJSON("/admin/api/v1/resources/categories/actions/force-delete/selection", keys), http.StatusNotFound},
	} {
		if tt.res.Status != tt.status {
			t.Errorf("%s: got %d %s", what, tt.res.Status, tt.res.Body)
		}
	}
	if live, binned := panel.stored(t); live != 0 || binned != 2 {
		t.Errorf("got %d and %d", live, binned)
	}
	if detail := get[api.RecordDetail](t, ben, strings.TrimPrefix(mine, "/admin/api/v1")); detail.CanRestore || detail.CanForceDelete {
		t.Errorf("a viewer is offered %+v", detail)
	}
}

// Whatever the key, nothing but the record it names is touched.
func FuzzTrashKey(f *testing.F) {
	now := &current{TB: f}
	panel := noted(now, unlimited())
	ana := panel.as("Ana")
	panel.note(f, "Lamp", 1, false)
	for _, key := range []string{"0", "-1", "1", "abc", "1 or 1=1", "1e9", "%", "99999999999999999999", "../restore"} {
		f.Add(key)
	}

	f.Fuzz(func(t *testing.T, key string) {
		now.TB = t
		at := notesAt + "/trash/" + url.PathEscape(key)
		for _, res := range []*webtest.Response{ana.GetJSON(at), ana.PostJSON(at+"/restore", nil), ana.DeleteJSON(at)} {
			if res.Status >= http.StatusInternalServerError {
				t.Errorf("%q: got %d %s", key, res.Status, res.Body)
			}
		}
		if live, _ := panel.stored(t); live != 1 {
			t.Errorf("%q: a live note is gone", key)
		}
	})
}

// purgedOneByOne is notes nobody may move to the trash, emptied one at a time.
type purgedOneByOne struct{ guardedNotes }

func (purgedOneByOne) Meta() resource.Meta {
	return resource.Meta{Slug: "purged", Label: "Purged", NoBulkDelete: true}
}

func (p purgedOneByOne) Policy() policy.Policy {
	rules := p.guardedNotes.Policy().(policy.For[testapp.User, hushed])
	rules.Delete = nil

	return rules
}

func TestTheAPISaysWhetherSeveralMayBeDeletedForGood(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		resource resource.Resource
		slug     string
		want     bool
	}{
		"as usual":   {guardedNotes{}, "notes", true},
		"one by one": {purgedOneByOne{}, "purged", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
				cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
				cfg.Resources = []resource.Resource{tt.resource, teamCategories{}}
			}))
			ana := testapp.User{Name: "Ana", Email: "ana@example.com"}
			if err := model.Create(client.Context(), &ana); err != nil {
				t.Fatal(err)
			}

			res := client.ActingAs(&ana).GetJSON("/admin/api/v1/resources/" + tt.slug).AssertOK()
			var got struct {
				CanForceDelete bool  `json:"can_force_delete"`
				Several        *bool `json:"bulk_force_delete"`
			}
			if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
				t.Fatal(err)
			}
			if !got.CanForceDelete || got.Several == nil || *got.Several != tt.want {
				t.Errorf("got %s", res.Body)
			}
		})
	}
}
