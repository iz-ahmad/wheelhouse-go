package wheelhouse_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// found is a resource for the palette, with a policy each test shapes.
type found[T any] struct {
	resource.Base[T]
	slug    string
	columns []column.Column
	policy  policy.Policy
	leftOut bool
	tabs    []tab.Tab
}

func (f found[T]) Meta() resource.Meta {
	return resource.Meta{Slug: f.slug, DefaultSort: "id", NoGlobalSearch: f.leftOut}
}

func (f found[T]) Table() []column.Column { return f.columns }

func (f found[T]) Policy() policy.Policy { return f.policy }

func (f found[T]) Tabs() []tab.Tab { return f.tabs }

// readable lets everyone list and open the records that scope allows.
func readable[T any](scope func(context.Context, *model.Builder[T]) *model.Builder[T]) policy.For[testapp.User, T] {
	return policy.For[testapp.User, T]{
		ViewAny: everyone,
		View:    func(*T) auth.Ability[testapp.User] { return everyone() },
		Scope:   scope,
	}
}

func team1[T any](_ context.Context, q *model.Builder[T]) *model.Builder[T] {
	return q.WhereEq("team_id", 1)
}

func foundPosts(p policy.Policy) found[testapp.Post] {
	return found[testapp.Post]{slug: "posts", policy: p, columns: []column.Column{column.Text("title").Searchable(), column.Text("body").Searchable()}}
}

func foundCategories(p policy.Policy) found[testapp.Category] {
	return found[testapp.Category]{slug: "categories", policy: p, columns: []column.Column{column.Text("name").Searchable()}}
}

func foundTags(p policy.Policy) found[testapp.Tag] {
	return found[testapp.Tag]{slug: "tags", policy: p, columns: []column.Column{column.Text("name").Searchable()}}
}

// searching is a signed-in browser on a panel over records that say "blue".
func searching(t *testing.T, resources ...resource.Resource) (*laraveltest.Client, *testapp.User) {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = resources
	}))
	user := testapp.User{Name: "Ana", Email: "ana@blue.test", Password: "hashed-password-value"}
	seed(t, client, &user)
	ours, theirs := "blue ink", "blue paint"
	seed(t, client, &testapp.Post{TeamID: 1, AuthorID: user.ID, Title: "Blue pen", Body: &ours, Price: testapp.Money{Currency: "USD"}},
		&testapp.Post{TeamID: 2, AuthorID: user.ID, Title: "Blue brush", Body: &theirs, Price: testapp.Money{Currency: "USD"}})
	seed(t, client, &testapp.Category{TeamID: 1, Name: "Blue things"}, &testapp.Category{TeamID: 2, Name: "Blue secrets"})
	seed(t, client, &testapp.Tag{Name: "blue"})

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), &user
}

// listed is each group as "slug: title, title".
func listed(results api.SearchResults) []string {
	out := []string{}
	for _, group := range results.Groups {
		var titles []string
		for _, hit := range group.Hits {
			titles = append(titles, hit.Title)
		}
		out = append(out, group.Slug+": "+strings.Join(titles, ", "))
	}

	return out
}

func searchFor(t *testing.T, client *laraveltest.Client, text string) api.SearchResults {
	t.Helper()

	return get[api.SearchResults](t, client, "/search?search="+text)
}

func TestThePaletteStaysInsideEveryScope(t *testing.T) {
	t.Parallel()

	client, _ := searching(t,
		foundPosts(readable(team1[testapp.Post])),
		foundCategories(readable(team1[testapp.Category])),
		foundTags(readable[testapp.Tag](func(_ context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] { return q })),
	)

	got := searchFor(t, client, "blue")

	want := []string{"posts: Blue pen", "categories: Blue things", "tags: blue"}
	if !slices.Equal(listed(got), want) || got.Missing == nil || len(got.Missing) != 0 {
		t.Errorf("got %v, missing %v, want %v", listed(got), got.Missing, want)
	}
	if hit := got.Groups[0].Hits[0]; hit.Detail != "blue ink" || hit.Key == "" || got.Groups[0].Label != "Posts" {
		t.Errorf("got %+v in %q", hit, got.Groups[0].Label)
	}
}

// A list opened without a tab is on its first, which may not show a match.
func TestAGroupSaysWhichTabShowsEveryMatch(t *testing.T) {
	t.Parallel()

	blue := tab.Where("blue", func(_ context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] {
		return q.WhereEq("name", "blue")
	})
	for name, tt := range map[string]struct {
		tabs    []tab.Tab
		tab     string
		partial bool
	}{
		"no tabs":           {nil, "", false},
		"all, not first":    {[]tab.Tab{blue, tab.All()}, "all", false},
		"no tab shows them": {[]tab.Tab{blue}, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tags := foundTags(readable[testapp.Tag](func(_ context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] { return q }))
			tags.tabs = tt.tabs
			client, _ := searching(t, tags)

			got := searchFor(t, client, "blue")

			if len(got.Groups) != 1 || got.Groups[0].Tab != tt.tab || got.Groups[0].Partial != tt.partial {
				t.Errorf("got %+v, want tab %q, partial %v", got.Groups, tt.tab, tt.partial)
			}
		})
	}
}

func TestARefusedResourceIsntSearchedOrNamed(t *testing.T) {
	t.Parallel()

	var scoped atomic.Bool
	refused := readable(func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		scoped.Store(true)

		return q
	})
	refused.ViewAny = func() auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return auth.Deny("No.") }
	}
	client, _ := searching(t, foundPosts(readable(team1[testapp.Post])), foundCategories(refused))

	got := searchFor(t, client, "blue")

	if !slices.Equal(listed(got), []string{"posts: Blue pen"}) || len(got.Missing) != 0 || scoped.Load() {
		t.Errorf("got %v, missing %v, searched %v", listed(got), got.Missing, scoped.Load())
	}
	client.AssertNothingReported()
}

func TestResourcesWithNoRecordPageOrLeftOutArentSearched(t *testing.T) {
	t.Parallel()

	noPage := readable(team1[testapp.Category])
	noPage.View = nil
	tags := foundTags(policy.For[testapp.User, testapp.Tag]{ViewAny: everyone, View: func(*testapp.Tag) auth.Ability[testapp.User] { return everyone() }, AllRecords: true})
	tags.leftOut = true
	client, _ := searching(t, foundPosts(readable(team1[testapp.Post])), foundCategories(noPage), tags)

	got := searchFor(t, client, "blue")

	if !slices.Equal(listed(got), []string{"posts: Blue pen"}) || len(got.Missing) != 0 {
		t.Errorf("got %v, missing %v", listed(got), got.Missing)
	}
}

func TestOneBrokenResourceDoesntHideTheOthers(t *testing.T) {
	t.Parallel()

	broken := readable(func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		return q.WhereEq("no_such_column", 1)
	})
	client, _ := searching(t, foundPosts(readable(team1[testapp.Post])), foundCategories(broken))

	res := client.GetJSON("/admin/api/v1/search?search=blue").AssertOK()

	got := searchFor(t, client, "blue")
	if !slices.Equal(listed(got), []string{"posts: Blue pen"}) || !slices.Equal(got.Missing, []string{"Categories"}) {
		t.Errorf("got %v, missing %v", listed(got), got.Missing)
	}
	if strings.Contains(res.Body, "no_such_column") || strings.Contains(strings.ToLower(res.Body), "select") {
		t.Errorf("the answer holds the database's error: %s", res.Body)
	}
}

func TestASlowResourceIsLeftOut(t *testing.T) {
	t.Parallel()

	slow := readable(team1[testapp.Category])
	slow.ViewAny = func() auth.Ability[testapp.User] {
		return func(ctx context.Context, _ *testapp.User) error {
			<-ctx.Done()

			return ctx.Err()
		}
	}
	client, _ := searching(t, foundPosts(readable(team1[testapp.Post])), foundCategories(slow))

	got := searchFor(t, client, "blue")

	if !slices.Equal(listed(got), []string{"posts: Blue pen"}) || !slices.Equal(got.Missing, []string{"Categories"}) {
		t.Errorf("got %v, missing %v", listed(got), got.Missing)
	}
}

// The limit is for the whole search, so it doesn't grow with the resources.
func TestThePaletteAnswersInTimeHoweverManyResourcesAreSlow(t *testing.T) {
	t.Parallel()

	stuck := func(ctx context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] {
		<-ctx.Done()

		return q
	}
	resources := []resource.Resource{foundPosts(readable(team1[testapp.Post]))}
	for i := range 9 {
		slow := foundTags(readable[testapp.Tag](stuck))
		slow.slug = "tags-" + strconv.Itoa(i)
		resources = append(resources, slow)
	}
	refused := readable(team1[testapp.Category])
	refused.ViewAny = func() auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return auth.Deny("No.") }
	}
	client, _ := searching(t, append(resources, foundCategories(refused))...)
	before := date.Now(client.Context())

	got := searchFor(t, client, "blue")

	if took := date.Now(client.Context()).Sub(before); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
	if !slices.Equal(listed(got), []string{"posts: Blue pen"}) || len(got.Missing) != 9 || slices.Contains(got.Missing, "Categories") {
		t.Errorf("got %v, missing %v", listed(got), got.Missing)
	}
}

func TestAPolicyThatFailsIsReportedAndNamedMissing(t *testing.T) {
	t.Parallel()

	down := errors.New("the roles service is down")
	failing := readable(team1[testapp.Category])
	failing.ViewAny = func() auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return down }
	}
	client, _ := searching(t, foundCategories(failing))

	res := client.GetJSON("/admin/api/v1/search?search=blue").AssertOK()

	if strings.Contains(res.Body, "roles service") {
		t.Errorf("the answer holds the error: %s", res.Body)
	}
	client.AssertReported(down)
}

func TestFiveHitsAndMore(t *testing.T) {
	t.Parallel()

	client, _ := searching(t, foundTags(policy.For[testapp.User, testapp.Tag]{ViewAny: everyone, View: func(*testapp.Tag) auth.Ability[testapp.User] { return everyone() }, AllRecords: true}))
	for i := range 5 {
		seed(t, client, &testapp.Tag{Name: "green " + strconv.Itoa(i)})
	}

	if got := searchFor(t, client, "green"); len(got.Groups) != 1 || len(got.Groups[0].Hits) != 5 || got.Groups[0].More {
		t.Errorf("five matches: got %+v", got.Groups)
	}
	seed(t, client, &testapp.Tag{Name: "green 5"})
	if got := searchFor(t, client, "green"); len(got.Groups) != 1 || len(got.Groups[0].Hits) != 5 || !got.Groups[0].More {
		t.Errorf("six matches: got %+v", got.Groups)
	}
}

func TestSecretsNeverReachThePalette(t *testing.T) {
	t.Parallel()

	client, _ := searching(t, found[testapp.User]{slug: "users", policy: policy.For[testapp.User, testapp.User]{
		ViewAny: everyone, View: func(*testapp.User) auth.Ability[testapp.User] { return everyone() }, AllRecords: true,
	}, columns: []column.Column{column.Text("name").Searchable(), column.Text("email").Searchable()}})

	res := client.GetJSON("/admin/api/v1/search?search=blue").AssertOK()

	got := searchFor(t, client, "blue")
	if !slices.Equal(listed(got), []string{"users: Ana"}) || got.Groups[0].Hits[0].Detail != "ana@blue.test" {
		t.Errorf("got %+v", got.Groups)
	}
	if strings.Contains(res.Body, "hashed-password-value") {
		t.Error("the password's hash is in the answer")
	}
}

func TestBlankTextRunsNoQuery(t *testing.T) {
	t.Parallel()

	var scoped atomic.Int32
	counted := readable(func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		scoped.Add(1)

		return q
	})
	client, _ := searching(t, foundCategories(counted))

	for _, text := range []string{"", "%20%09"} {
		if got := searchFor(t, client, text); got.Groups == nil || len(got.Groups) != 0 {
			t.Errorf("%q: got %+v", text, got)
		}
	}
	if scoped.Load() != 0 {
		t.Errorf("queried %d times", scoped.Load())
	}
}

func TestAPaletteSearchIsLimited(t *testing.T) {
	t.Parallel()

	client, user := searching(t, foundCategories(readable(team1[testapp.Category])))
	other := testapp.User{Name: "Ben", Email: "ben@example.com", Password: "x"}
	seed(t, client, &other)
	// The limit refills as time passes, and 120 requests can take a while.
	client.Freeze()

	client.GetJSON("/admin/api/v1/search?search=" + strings.Repeat("a", 101)).AssertStatus(http.StatusUnprocessableEntity)
	for range 120 {
		client.GetJSON("/admin/api/v1/search?search=blue").AssertOK()
	}

	client.GetJSON("/admin/api/v1/search?search=blue").AssertStatus(http.StatusTooManyRequests)
	client.ActingAs(&other).GetJSON("/admin/api/v1/search?search=blue").AssertOK()
	client.ActingAs(user).GetJSON("/admin/api/v1/search?search=blue").AssertStatus(http.StatusTooManyRequests)
}

func TestAGuestCantSearch(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{foundCategories(readable(team1[testapp.Category]))}
	}))

	client.GetJSON("/admin/api/v1/search?search=blue").AssertStatus(http.StatusUnauthorized)
}

func TestThePaletteAsksTheEngineAndKeepsItsOrder(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client, _ := searchedMemos(t, stub)

	got := searchFor(t, client, "x")

	if !slices.Equal(listed(got), []string{"memos: three, one, two"}) || stub.times() != 1 {
		t.Errorf("got %v, engine asked %d times", listed(got), stub.times())
	}
}
