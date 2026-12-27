package screens_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type findable struct {
	resource.Base[testapp.Post]
	columns []column.Column
	meta    resource.Meta
	listed  bool
}

func (f findable) Meta() resource.Meta { return f.meta }

func (f findable) Table() []column.Column { return f.columns }

func (f findable) Policy() policy.Policy {
	p := policy.For[testapp.User, testapp.Post]{
		ViewAny:    func() auth.Ability[testapp.User] { return func(context.Context, *testapp.User) error { return nil } },
		AllRecords: true,
	}
	if !f.listed {
		p.View = func(*testapp.Post) auth.Ability[testapp.User] { return p.ViewAny() }
	}

	return p
}

func screenOf(t *testing.T, r resource.Resource) *screens.Screen {
	t.Helper()

	var found problems.List
	out := screens.Build([]resource.Resource{r}, screens.Options{UserType: reflect.TypeFor[testapp.User]()}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return out[0]
}

func TestWhichResourcesTakePartInGlobalSearch(t *testing.T) {
	t.Parallel()

	title := []column.Column{column.Text("title").Searchable()}
	for name, tt := range map[string]struct {
		resource resource.Resource
		want     bool
	}{
		"a searchable list with a record page": {findable{columns: title}, true},
		"nothing to search":                    {findable{columns: []column.Column{column.Text("title")}}, false},
		"left out":                             {findable{columns: title, meta: resource.Meta{NoGlobalSearch: true}}, false},
		"no record page":                       {findable{columns: title, listed: true}, false},
	} {
		if got := screenOf(t, tt.resource).Global(); got != tt.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestAHitReadsAsTheListDoes(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, nil)
	body := "walnut"
	posts := []*testapp.Post{
		{TeamID: 1, AuthorID: 1, Title: "Desk", Body: &body, Price: testapp.Money{Currency: "USD"}},
		{TeamID: 1, AuthorID: 1, Title: "", Body: &body, Price: testapp.Money{Currency: "USD"}},
	}
	for _, post := range posts {
		if err := model.Create(client.Context(), post); err != nil {
			t.Fatal(err)
		}
	}
	shout := column.Text("body").Searchable().Display(func(_ context.Context, v any) string { return "made of " + v.(string) })
	s := screenOf(t, findable{columns: []column.Column{column.Text("title").Searchable(), shout}, meta: resource.Meta{DefaultSort: "id"}})

	hits, more, err := s.Find(client.Context(), "walnut")

	if err != nil || more || len(hits) != 2 {
		t.Fatalf("got %+v, more %v, %v", hits, more, err)
	}
	titles := []string{hits[0].Title, hits[1].Title}
	if !slices.Equal(titles, []string{"Desk", hits[1].Key}) || hits[0].Detail != "made of walnut" {
		t.Errorf("got %+v: an empty title should read as the key, and the detail as the list shows it", hits)
	}
}

func TestATitleTheTableLeavesOutStillNamesAHit(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, nil)
	body := "walnut"
	if err := model.Create(client.Context(), &testapp.Post{TeamID: 1, AuthorID: 1, Title: "Desk", Body: &body, Price: testapp.Money{Currency: "USD"}}); err != nil {
		t.Fatal(err)
	}
	s := screenOf(t, findable{columns: []column.Column{column.Text("body").Searchable()}})

	hits, _, err := s.Find(client.Context(), "walnut")

	if err != nil || len(hits) != 1 || hits[0].Title != "Desk" || hits[0].Detail != "walnut" {
		t.Errorf("got %+v, %v", hits, err)
	}
}

func TestABlankSearchFindsNothing(t *testing.T) {
	t.Parallel()

	s := screenOf(t, findable{columns: []column.Column{column.Text("title").Searchable()}})

	// There is no application to query: a query would panic.
	hits, more, err := s.Find(context.Background(), " \t ")

	if hits != nil || more || err != nil {
		t.Errorf("got %+v, %v, %v", hits, more, err)
	}
}
