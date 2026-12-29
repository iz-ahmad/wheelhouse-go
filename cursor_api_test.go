package wheelhouse_test

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type pagedNotes struct{ resource.Base[testapp.Note] }

func (pagedNotes) Meta() resource.Meta {
	return resource.Meta{Paging: resource.CursorPaging, DefaultSort: "rank"}
}

func keysOf(records api.Records) []string {
	out := []string{}
	for _, record := range records.Data {
		out = append(out, record.Key)
	}

	return out
}

// walk reads two pages and the way back.
func walk(t *testing.T, client *laraveltest.Client, path string, want []string) {
	t.Helper()

	first := get[api.Records](t, client, path+"per_page=10")
	if first.PreviousCursor != nil || first.NextCursor == nil || !first.HasMore || !slices.Equal(keysOf(first), want[:10]) {
		t.Fatalf("%s: the first page: %v, previous %v, next %v", path, keysOf(first), first.PreviousCursor, first.NextCursor)
	}
	second := get[api.Records](t, client, path+"per_page=10&cursor="+url.QueryEscape(*first.NextCursor))
	if second.NextCursor != nil || second.PreviousCursor == nil || second.HasMore || !slices.Equal(keysOf(second), want[10:]) {
		t.Fatalf("%s: the second page: %v, previous %v, next %v", path, keysOf(second), second.PreviousCursor, second.NextCursor)
	}
	back := get[api.Records](t, client, path+"per_page=10&cursor="+url.QueryEscape(*second.PreviousCursor))
	if !slices.Equal(keysOf(back), want[:10]) {
		t.Errorf("%s: back: %v", path, keysOf(back))
	}
}

func TestPagesByCursorOverTheAPI(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{pagedNotes{}, resource.Of[testapp.Tag]()})
	var live, gone []string
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := range 24 {
		note := testapp.Note{Title: "n", Rank: int64(i)}
		if i%2 == 1 {
			note.DeletedAt = &now
		}
		seed(t, client, &note)
		if i%2 == 1 {
			gone = append(gone, strconv.FormatInt(note.ID, 10))
		} else {
			live = append(live, strconv.FormatInt(note.ID, 10))
		}
	}

	walk(t, client, "/resources/notes/records?", live)
	walk(t, client, "/resources/notes/records?tab=trash&", gone)

	for slug, want := range map[string]string{"notes": "cursor", "tags": "numbered"} {
		if got := get[api.Resource](t, client, "/resources/"+slug).Paging; got != want {
			t.Errorf("%s: paged %q", slug, got)
		}
	}
	if got := get[api.Records](t, client, "/resources/tags/records?cursor=x"); got.NextCursor != nil || got.PreviousCursor != nil {
		t.Errorf("numbered pages gave a cursor: %v", got.NextCursor)
	}
}

// A cursor arrives in an address anyone may write.
func FuzzCursor(f *testing.F) {
	now := &current{TB: f}
	client := testapp.New(now, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{pagedNotes{}}
	}))
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	seed(f, client, &user)
	for i := range 12 {
		seed(f, client, &testapp.Note{Title: "n", Rank: int64(i)})
	}
	client = client.ActingAs(&user)
	const path = "/admin/api/v1/resources/notes/records?per_page=10"
	first := decode[api.Records](f, client.GetJSON(path))

	for _, sent := range []string{*first.NextCursor, "", "*", "e30", "eyJfb3JkZXIiOiJyYW5rIn0", "bnVsbA"} {
		f.Add(sent, "rank")
	}
	f.Add(*first.NextCursor, "-title")

	f.Fuzz(func(t *testing.T, cursor, sort string) {
		now.TB = t
		query := url.Values{"cursor": {cursor}, "sort": {sort}}
		client.GetJSON(path + "&" + query.Encode()).AssertOK()
	})
}
