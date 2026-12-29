package meta_test

// These tests fail if the framework changes a rule that package meta mirrors.

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/search"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func create[T any](t *testing.T, ctx context.Context, row *T) {
	t.Helper()

	if err := model.Create(ctx, row); err != nil {
		t.Fatal(err)
	}
}

func insert(t *testing.T, ctx context.Context, table string, values db.Values) {
	t.Helper()

	if err := db.Table(table).Insert(ctx, values); err != nil {
		t.Fatal(err)
	}
}

func first[T any](t *testing.T, ctx context.Context, relation string) T {
	t.Helper()

	rows, err := model.Query[T]().With(relation).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}

	return rows[0]
}

func TestTheFrameworkQueriesOurTableAndColumns(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()

	for _, typ := range []reflect.Type{reflect.TypeFor[testapp.Post](), reflect.TypeFor[testapp.User]()} {
		m, err := meta.Of(typ)
		if err != nil {
			t.Fatal(err)
		}

		columns, err := schema.Columns(ctx, m.Table)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range m.Columns {
			if !slices.ContainsFunc(columns, func(i db.ColumnInfo) bool { return i.Name == c.Name }) {
				t.Errorf("table %s has no column %q", m.Table, c.Name)
			}
		}
	}

	query, _, err := model.Query[testapp.Post]().ToSQL(ctx)
	if err != nil {
		t.Fatal(err)
	}
	query = strings.NewReplacer(`"`, "", "`", "").Replace(query)
	post, err := meta.Of(reflect.TypeFor[testapp.Post]())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range post.Columns {
		if !strings.Contains(query, post.Table+"."+c.Name) {
			t.Errorf("the framework's query %q doesn't select %s.%s", query, post.Table, c.Name)
		}
	}
}

// Rows are written with only the keys meta reports, then loaded by the framework.

func TestBelongsToKeys(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	user := testapp.User{Name: "Ana"}
	create(t, ctx, &user)
	post := testapp.Post{Title: "Hello"}
	create(t, ctx, &post)

	posts, err := meta.Of(reflect.TypeFor[testapp.Post]())
	if err != nil {
		t.Fatal(err)
	}
	author, _ := posts.Relation("author")
	if author.OwnerKey != "id" {
		t.Fatalf("got owner key %q", author.OwnerKey)
	}
	if _, err := db.Table(posts.Table).Where("id", "=", post.ID).Update(ctx, db.Values{author.ForeignKey: user.ID}); err != nil {
		t.Fatal(err)
	}

	if got := first[testapp.Post](t, ctx, author.Name); got.Author == nil || got.Author.Name != "Ana" {
		t.Fatalf("got author %+v", got.Author)
	}
}

func TestHasOneKeys(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	user := testapp.User{Name: "Ana"}
	create(t, ctx, &user)

	users, err := meta.Of(reflect.TypeFor[testapp.User]())
	if err != nil {
		t.Fatal(err)
	}
	profile, _ := users.Relation("profile")
	insert(t, ctx, "profiles", db.Values{profile.ForeignKey: user.ID, "bio": "Writer"})

	if got := first[testapp.User](t, ctx, profile.Name); got.Profile == nil || got.Profile.Bio != "Writer" {
		t.Fatalf("got profile %+v", got.Profile)
	}
}

func TestHasManyKeys(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	post := testapp.Post{Title: "Hello"}
	create(t, ctx, &post)

	posts, err := meta.Of(reflect.TypeFor[testapp.Post]())
	if err != nil {
		t.Fatal(err)
	}
	comments, _ := posts.Relation("comments")
	insert(t, ctx, "comments", db.Values{comments.ForeignKey: post.ID, "body": "Nice"})

	if got := first[testapp.Post](t, ctx, comments.Name); len(got.Comments) != 1 {
		t.Fatalf("got comments %+v", got.Comments)
	}
}

func loadsEveryRelation[T any](t *testing.T, ctx context.Context) {
	t.Helper()

	m, err := meta.Of(reflect.TypeFor[T]())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Relations) == 0 {
		t.Fatalf("%s has no relations", m.Type)
	}
	for _, r := range m.Relations {
		field := reflect.ValueOf(first[T](t, ctx, r.Name)).FieldByIndex(r.Index)
		if field.IsZero() || field.Kind() == reflect.Slice && field.Len() == 0 {
			t.Errorf("With(%q) didn't fill %s.%s", r.Name, m.Type, r.Field)
		}
	}
}

func TestTheFrameworkLoadsEveryRelation(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	user := testapp.User{Name: "Ana"}
	create(t, ctx, &user)
	create(t, ctx, &testapp.Profile{UserID: user.ID, Bio: "Writer"})
	post := testapp.Post{Title: "Hello", AuthorID: user.ID}
	create(t, ctx, &post)
	create(t, ctx, &testapp.Comment{PostID: post.ID, Body: "Nice"})
	tag := testapp.Tag{Name: "news"}
	create(t, ctx, &tag)
	insert(t, ctx, "post_tag", db.Values{"post_id": post.ID, "tag_id": tag.ID})

	loadsEveryRelation[testapp.Post](t, ctx)
	loadsEveryRelation[testapp.User](t, ctx)
}

func TestTheFrameworkReturnsToThePageUnderOurKey(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Get("/kept", func(r *web.Request) *web.Response {
				r.Session().Put(meta.IntendedKey, "/there")

				return auth.RedirectIntended("/elsewhere")
			})
		}
	}))

	client.WithoutRedirects().Get("/kept").AssertRedirect("/there")
}

func TestAnUnlistedModelIsToldApartByTheFrameworksWords(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, nil)

	_, err := search.Query[testapp.Category]("").Keys(client.Context())

	if !meta.NotSearchable(err) {
		t.Errorf("got %v", err)
	}
	if meta.NotSearchable(errors.New("the service is down")) || meta.NotSearchable(nil) {
		t.Error("another failure reads as an unlisted model")
	}
}

// The framework says of a builder's connection from On nowhere but in the field.
func TestTheFrameworkKeepsABuildersConnection(t *testing.T) {
	t.Parallel()

	conn := db.From(testapp.New(t, nil).Context())
	plain := model.Query[testapp.Post]()
	picked := plain.On(conn)

	for what, tt := range map[string]struct {
		builder any
		want    bool
	}{
		"none":             {plain, false},
		"On":               {picked, true},
		"On, then more":    {picked.WhereEq("id", 1).Reorder(), true},
		"On inside Scope":  {plain.Scope(func(q *model.Builder[testapp.Post]) *model.Builder[testapp.Post] { return q.On(conn) }), true},
		"not a builder":    {struct{}{}, true},
		"nil is no choice": {plain.On(nil), false},
	} {
		if got := meta.PicksConnection(tt.builder); got != tt.want {
			t.Errorf("%s: got %t", what, got)
		}
	}
}
