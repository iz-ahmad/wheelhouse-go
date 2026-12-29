package screens_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// paged pages by cursor, with a table and a default sort when written.
type pagedMeetings struct {
	resource.Base[testapp.Meeting]
	sort string
}

func (p pagedMeetings) Meta() resource.Meta {
	return resource.Meta{Paging: resource.CursorPaging, DefaultSort: p.sort}
}

type writtenMeetings struct {
	pagedMeetings
	columns []column.Column
}

func (w writtenMeetings) Table() []column.Column { return w.columns }

type looseTime struct {
	ID        int64
	Name      string
	CreatedAt *time.Time
}

type pagedLoose struct{ resource.Base[looseTime] }

func (pagedLoose) Meta() resource.Meta { return resource.Meta{Paging: resource.CursorPaging} }

type inexact struct {
	ID     int64
	Name   string
	Score  float32
	Weight float64
}

type pagedInexact struct {
	resource.Base[inexact]
	sort string
}

func (p pagedInexact) Meta() resource.Meta {
	return resource.Meta{Paging: resource.CursorPaging, DefaultSort: p.sort}
}

type writtenInexact struct{ pagedInexact }

func (writtenInexact) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Number("score").Sortable()}
}

// A float32 is rounded once it is read, so no cursor finds its row again.
func TestCursorPagesDontSortAFloat32(t *testing.T) {
	t.Parallel()

	derived := screen(t, pagedInexact{})
	if got := sortable(derived); slices.Contains(got, "score") ||
		!slices.Contains(got, "name") || !slices.Contains(got, "weight") {
		t.Errorf("sortable: %v", got)
	}
	for want, r := range map[string]resource.Resource{
		`Table: column.Number("score") is Sortable, but cursor pages can't hold its values exactly.`: writtenInexact{},
		`DefaultSort: cursor pages can't hold "score" exactly.`:                                      pagedInexact{sort: "score"},
	} {
		if got := startupProblems(r, true); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

type oddlyPaged struct{ resource.Base[testapp.Product] }

func (oddlyPaged) Meta() resource.Meta { return resource.Meta{Paging: 7} }

func sortable(s *screens.Screen) []string {
	out := []string{}
	for _, c := range s.Columns {
		if c.Sortable {
			out = append(out, c.Name)
		}
	}

	return out
}

func TestCursorPagesDontSortWhatCanBeEmpty(t *testing.T) {
	t.Parallel()

	numbered := screen(t, resource.Of[testapp.Meeting]())
	derived := screen(t, pagedMeetings{})
	for _, name := range []string{"starts_at", "ratio"} {
		if !slices.Contains(sortable(numbered), name) || slices.Contains(sortable(derived), name) {
			t.Errorf("%s: numbered %v, by cursor %v", name, sortable(numbered), sortable(derived))
		}
	}
	if !slices.Contains(sortable(derived), "name") {
		t.Errorf("got %v", sortable(derived))
	}

	// Without a DefaultSort, the newest first, unless some have no date.
	if got := screen(t, pagedLoose{}).Sort; got != "-id" {
		t.Errorf("sorted by %q", got)
	}

	for want, r := range map[string]resource.Resource{
		`Table: column.DateTime("starts_at") is Sortable, but it can be empty, which cursor pages can't sort.`: writtenMeetings{
			columns: []column.Column{column.Text("name"), column.DateTime("starts_at").Sortable()},
		},
		`Table: column.Money("deposit") is Sortable, but it can be empty, which cursor pages can't sort.`: writtenMeetings{
			columns: []column.Column{column.Text("name"), column.Money("deposit").Currency("EUR").Sortable()},
		},
		`DefaultSort: "starts_at" can be empty, which cursor pages can't sort.`: pagedMeetings{sort: "-starts_at"},
		`Meta.Paging is 7, which isn't one of them.`:                            oddlyPaged{},
	} {
		if got := startupProblems(r, true); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

type pagedProducts struct{ resource.Base[testapp.Product] }

func (pagedProducts) Meta() resource.Meta { return resource.Meta{Paging: resource.CursorPaging} }

func TestAListByCursor(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("a"), product("b"), product("c"), product("d"), product("e"))
	s := screen(t, pagedProducts{})
	two := pagination.Page{Number: 1, Size: 2}

	first := list(t, a, s, screens.Request{Page: two, Sort: "name"})
	second := list(t, a, s, screens.Request{Page: two, Sort: "name", Cursor: first.Next})
	back := list(t, a, s, screens.Request{Page: two, Sort: "name", Cursor: second.Previous})

	names := func(l screens.List) []string {
		out := []string{}
		for _, row := range l.Rows {
			out = append(out, *row.Cells["name"].Value)
		}

		return out
	}
	if !slices.Equal(names(first), []string{"a", "b"}) || !slices.Equal(names(second), []string{"c", "d"}) || !slices.Equal(names(back), names(first)) {
		t.Errorf("got %v, %v, %v", names(first), names(second), names(back))
	}
	if first.Previous != "" || first.Next == "" || first.Total == nil || first.Total.N != 5 {
		t.Errorf("got %+v", first.Total)
	}
	// A page number means nothing here.
	if got := list(t, a, s, screens.Request{Page: pagination.Page{Number: 3, Size: 2}, Sort: "name"}); !slices.Equal(names(got), []string{"a", "b"}) {
		t.Errorf("page 3: %v", names(got))
	}
}
