package wheelhousetest_test

import (
	"context"
	"strconv"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

type unsearchable struct{ resource.Base[testapp.Tag] }

func (unsearchable) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{
		ViewAny: staff,
		View:    Tags{}.Policy().(policy.For[testapp.User, testapp.Tag]).View,
		Scope: func(_ context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] {
			return q.WhereEq("no_such_column", 1)
		},
	}
}

func TestSearchingEverything(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	a.tag(t, "lamp shade")
	a.tag(t, "secret")

	wheelhousetest.As(t, a.client, a.member).Search("lamp sh").AssertHas("tags", "lamp shade").AssertLacks("tags", "secret")
	wheelhousetest.As(t, a.client, a.member).Search("secr").AssertLacks("tags", "secret")

	search := func(text string, check func(*wheelhousetest.SearchResults)) func(*wheelhousetest.Panel) {
		return func(p *wheelhousetest.Panel) { check(p.Search(text)) }
	}
	fails(t, a, a.member, search("lamp", func(r *wheelhousetest.SearchResults) { r.AssertHas("tags", "nothing") }), who(a.member), "nothing", "lamp shade")
	fails(t, a, a.member, search("lamp", func(r *wheelhousetest.SearchResults) { r.AssertLacks("tags", "lamp shade") }), who(a.member), "lamp shade")
	fails(t, a, a.member, search("lamp", func(r *wheelhousetest.SearchResults) { r.AssertLacks("tagz", "lamp shade") }), "tagz", "tags")
	fails(t, a, nil, search("lamp", func(*wheelhousetest.SearchResults) {}), "a guest", "401")

	// Tags list the newest first, so the first one made is past the five shown.
	a.tag(t, "chair oldest")
	for i := range 5 {
		a.tag(t, "chair "+strconv.Itoa(i))
	}
	fails(t, a, a.member, search("chair", func(r *wheelhousetest.SearchResults) { r.AssertLacks("tags", "chair oldest") }), "more", "5")
}

func TestASearchThatCouldNotLookEverywhereFails(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{unsearchable{}}
	}))
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "x"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	fails(t, app{client: client}, &user, func(p *wheelhousetest.Panel) { p.Search("lamp") }, "Tags", "couldn't be searched")
}

// quiet is a resource the palette never searches.
type quiet struct{ resource.Base[testapp.Tag] }

func (quiet) Meta() resource.Meta { return resource.Meta{Slug: "quiet", NoGlobalSearch: true} }

// refused is a resource the palette searches, and nobody may open.
type refused struct {
	resource.Base[testapp.Category]
}

func (refused) Meta() resource.Meta { return resource.Meta{Slug: "refused"} }

func (refused) Table() []column.Column { return []column.Column{column.Text("name").Searchable()} }

func (refused) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Deny("No.") }
		},
		AllRecords: true,
		View:       func(*testapp.Category) auth.Ability[testapp.User] { return staff() },
	}
}

// An assertion that nothing was found must not pass because nothing was looked for.
func TestASearchThatLooksForNothingFails(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{quiet{}, refused{}}
		cfg.AllowAll = true
	}))
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "x"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	a := app{client: client}

	wheelhousetest.As(t, client, &user).Search("lamp").AssertLacks("refused", "lamp")
	fails(t, a, &user, func(p *wheelhousetest.Panel) { p.Search("lamp").AssertLacks("quiet", "lamp") }, "quiet", "never searches")
	fails(t, a, &user, func(p *wheelhousetest.Panel) { p.Search("  ") }, "blank")
}
