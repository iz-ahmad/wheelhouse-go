package wheelhousetest_test

import (
	"context"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

type exportedNotes struct{ resource.Base[testapp.Note] }

func (exportedNotes) Table() []column.Column {
	return []column.Column{column.Text("title").Sortable(), column.Number("rank")}
}

func (exportedNotes) Filters() []filter.Filter { return []filter.Filter{filter.NumberRange("rank")} }

func TestTheExport(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return auth.Allow(true) }
		cfg.Resources = []resource.Resource{exportedNotes{}}
		cfg.AllowAll = true
	}))
	user := testapp.User{Name: "Admin", Email: "admin@example.com"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	for _, note := range []testapp.Note{{Title: "a", Rank: 1}, {Title: "b", Rank: 2}} {
		if err := model.Create(client.Context(), &note); err != nil {
			t.Fatal(err)
		}
	}
	notes := wheelhousetest.As(t, client, &user).Resource("notes")

	// Newest first, as the list has them.
	notes.Export().AssertRows([]string{"b", "2"}, []string{"a", "1"})
	notes.Filter("rank", "2..").Export().AssertRows([]string{"b", "2"})
	notes.Where(`{"all":[["rank","between","2.."]]}`).Export().AssertRows([]string{"b", "2"})

	a := app{client: client, admin: &user}
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) { p.Resource("notes").Export().AssertRows([]string{"a", "1"}) }, "exports")
}
