package records_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func via[P any](t *testing.T, parent *P, relation string) *records.Via {
	t.Helper()

	described, err := meta.Of(reflect.TypeFor[P]())
	if err != nil {
		t.Fatal(err)
	}
	link, err := meta.LinkOf(described, relation)
	if err != nil {
		t.Fatal(err)
	}
	column, ok := described.Column(link.Local)
	if !ok {
		t.Fatalf("%s has no column %q", described.Type, link.Local)
	}

	return &records.Via{Link: link, Value: reflect.ValueOf(parent).Elem().FieldByIndex(column.Index).Interface()}
}

func idsOf(records []any) []int64 {
	ids := make([]int64, len(records))
	for i, record := range records {
		ids[i] = reflect.ValueOf(record).Elem().FieldByName("ID").Int()
	}
	slices.Sort(ids)

	return ids
}

// reached is the keys the panel lists through the relationship, after checking
// that every other read of the same query agrees.
func reached(t *testing.T, ctx context.Context, source records.Source, scope records.Scope, through *records.Via) []int64 {
	t.Helper()

	q := records.Query{Scope: scope, Via: through, Columns: []string{"id"}, Sort: "id", Key: "id", Total: records.Exact, Page: pagination.Page{Number: 1, Size: 100}}
	page, err := source.List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	ids := idsOf(page.Records)
	keys, err := source.Keys(ctx, q, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	ordered, err := source.Ordered(ctx, q, 100)
	if err != nil {
		t.Fatal(err)
	}
	matching, err := source.Matching(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	q.Total = records.Cached
	counted, err := source.Count(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != len(ids) || len(ordered) != len(ids) || matching.N != len(ids) || counted.N != len(ids) || page.Total.N != len(ids) {
		t.Fatalf("listed %v with total %d, keys %v, ordered %v, matching %d, counted %d", ids, page.Total.N, keys, ordered, matching.N, counted.N)
	}

	return ids
}

func framework[R, P any](t *testing.T, ctx context.Context, parent *P, relation string) []int64 {
	t.Helper()

	found, err := model.Related[R](parent, relation).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(found))
	for i := range found {
		ids[i] = reflect.ValueOf(&found[i]).Elem().FieldByName("ID").Int()
	}
	slices.Sort(ids)

	return ids
}

func same[R, P any](t *testing.T, ctx context.Context, parent *P, relation string) {
	t.Helper()

	want := framework[R](t, ctx, parent, relation)
	got := reached(t, ctx, records.Of[R](), records.Everything, via(t, parent, relation))
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("%T %s: listed %v, the framework reads %v", parent, relation, got, want)
	}
}

func attached[P any](t *testing.T, ctx context.Context, parent *P, relation string, values db.Values, keys ...int64) {
	t.Helper()

	links := map[int64]db.Values{}
	for _, key := range keys {
		links[key] = values
	}
	if err := model.AttachWith(ctx, parent, links, relation); err != nil {
		t.Fatal(err)
	}
}

func TestARelationReadsWhatTheFrameworkReads(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	var (
		users    [2]testapp.User
		posts    [2]testapp.Post
		tags     [3]testapp.Tag
		projects [2]testapp.Project
		envs     [3]testapp.Environment
		videos   [2]testapp.Video
		labels   [3]testapp.Label
		members  [2]testapp.Member
		roles    [3]testapp.Role
	)
	for i := range 3 {
		tags[i] = testapp.Tag{Name: "tag"}
		labels[i] = testapp.Label{Name: "label"}
		roles[i] = testapp.Role{Name: "role"}
		made(t, ctx, &tags[i])
		made(t, ctx, &labels[i])
		made(t, ctx, &roles[i])
	}
	for i := range 2 {
		users[i] = testapp.User{Name: "user", Email: "user@example.com"}
		made(t, ctx, &users[i])
		posts[i] = testapp.Post{AuthorID: users[i].ID, Title: "post"}
		made(t, ctx, &posts[i])
		made(t, ctx, &testapp.Profile{UserID: users[i].ID, Bio: "bio"})
		made(t, ctx, &testapp.Comment{PostID: posts[i].ID, Body: "one"}, &testapp.Comment{PostID: posts[i].ID, Body: "two"})
		projects[i] = testapp.Project{Name: "project"}
		made(t, ctx, &projects[i])
		videos[i] = testapp.Video{Title: "video"}
		made(t, ctx, &videos[i])
		made(t, ctx, &testapp.Attachment{AttachableType: "video", AttachableID: videos[i].ID, Name: "still"})
		// Another type's record with the same key.
		made(t, ctx, &testapp.Attachment{AttachableType: "other", AttachableID: videos[i].ID, Name: "not a video's"})
		members[i] = testapp.Member{Name: "member"}
		made(t, ctx, &members[i])
	}
	for i, project := range []int{0, 0, 1} {
		envs[i] = testapp.Environment{ProjectID: projects[project].ID, Name: "env"}
		made(t, ctx, &envs[i])
		made(t, ctx, &testapp.Deployment{EnvironmentID: envs[i].ID, Name: "deploy"})
	}
	attached(t, ctx, &posts[0], "tags", nil, tags[0].ID, tags[1].ID)
	attached(t, ctx, &posts[1], "tags", nil, tags[2].ID)
	attached(t, ctx, &videos[0], "labels", nil, labels[0].ID, labels[1].ID)
	attached(t, ctx, &videos[1], "labels", nil, labels[0].ID)
	if err := db.Table("labelables").Insert(ctx, db.Values{"label_id": labels[2].ID, "labelable_id": videos[0].ID, "labelable_type": "other"}); err != nil {
		t.Fatal(err)
	}
	attached(t, ctx, &members[0], "roles", db.Values{"level": "lead"}, roles[0].ID)
	attached(t, ctx, &members[0], "roles", db.Values{"level": "member"}, roles[1].ID)
	attached(t, ctx, &members[1], "roles", db.Values{"level": "lead"}, roles[2].ID)

	same[testapp.Post](t, ctx, &users[0], "posts")
	same[testapp.Profile](t, ctx, &users[0], "profile")
	same[testapp.Comment](t, ctx, &posts[0], "comments")
	same[testapp.Tag](t, ctx, &posts[0], "tags")
	same[testapp.Environment](t, ctx, &projects[0], "environments")
	same[testapp.Deployment](t, ctx, &projects[0], "deployments")
	same[testapp.Deployment](t, ctx, &envs[0], "deployments")
	same[testapp.Attachment](t, ctx, &videos[0], "attachments")
	same[testapp.Attachment](t, ctx, &videos[0], "cover")
	same[testapp.Label](t, ctx, &videos[0], "labels")
	same[testapp.Video](t, ctx, &labels[0], "videos")
	same[testapp.Role](t, ctx, &members[0], "roles")
	same[testapp.Role](t, ctx, &members[0], "leads")

	if got := reached(t, ctx, records.Of[testapp.Role](), records.Everything, via(t, &members[0], "leads")); !slices.Equal(got, []int64{roles[0].ID}) {
		t.Errorf("the relationship's scope: listed %v, want the role led, %d", got, roles[0].ID)
	}
	for _, none := range []any{nil, (*int64)(nil)} {
		empty := via(t, &users[0], "posts")
		empty.Value = none
		if got := reached(t, ctx, records.Of[testapp.Post](), records.Everything, empty); len(got) != 0 {
			t.Errorf("a parent with no value in its key column (%T) reaches %v", none, got)
		}
	}
}

func TestARelationStaysInsideTheScope(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	post := testapp.Post{Title: "post"}
	shown, hidden, other := testapp.Tag{Name: "shown"}, testapp.Tag{Name: "hidden"}, testapp.Tag{Name: "other"}
	made(t, ctx, &post)
	made(t, ctx, &shown, &hidden, &other)
	attached(t, ctx, &post, "tags", nil, shown.ID, hidden.ID)

	scope := func(q any) any { return q.(*model.Builder[testapp.Tag]).Where("name", "<>", "hidden") }
	if got := reached(t, ctx, records.Of[testapp.Tag](), scope, via(t, &post, "tags")); !slices.Equal(got, []int64{shown.ID}) {
		t.Errorf("listed %v, want only %d", got, shown.ID)
	}
	// An alternative in the scope can't reach past the relationship.
	widening := func(q any) any {
		return q.(*model.Builder[testapp.Tag]).Where("name", "=", "shown").OrWhere("name", "=", "other")
	}
	if got := reached(t, ctx, records.Of[testapp.Tag](), widening, via(t, &post, "tags")); !slices.Equal(got, []int64{shown.ID}) {
		t.Errorf("listed %v, want only %d", got, shown.ID)
	}
}

func TestARelationLeavesOutTheTrash(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	project := testapp.Project{Name: "project"}
	made(t, ctx, &project)
	live := testapp.Environment{ProjectID: project.ID, Name: "live"}
	gone := testapp.Environment{ProjectID: project.ID, Name: "gone", DeletedAt: new(date.Now(ctx))}
	made(t, ctx, &live, &gone)
	kept := testapp.Deployment{EnvironmentID: live.ID, Name: "kept"}
	made(t, ctx, &kept,
		&testapp.Deployment{EnvironmentID: live.ID, Name: "trashed", DeletedAt: new(date.Now(ctx))},
		&testapp.Deployment{EnvironmentID: gone.ID, Name: "in a trashed environment"})

	source := records.Of[testapp.Deployment]().Kept("deleted_at")
	if got := reached(t, ctx, source, records.Everything, via(t, &project, "deployments")); !slices.Equal(got, []int64{kept.ID}) {
		t.Errorf("listed %v, want only %d", got, kept.ID)
	}
}

func TestTheOneOfManyIsTheFrameworks(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	first, second, empty := testapp.Project{Name: "first"}, testapp.Project{Name: "second"}, testapp.Project{Name: "empty"}
	made(t, ctx, &first, &second, &empty)
	one, two := testapp.Environment{ProjectID: first.ID, Name: "one"}, testapp.Environment{ProjectID: second.ID, Name: "two"}
	made(t, ctx, &one, &two)
	made(t, ctx, &testapp.Deployment{EnvironmentID: one.ID, Name: "old"})
	newest := testapp.Deployment{EnvironmentID: one.ID, Name: "new"}
	made(t, ctx, &newest)
	only := testapp.Deployment{EnvironmentID: two.ID, Name: "only"}
	made(t, ctx, &only)

	found, err := records.Of[testapp.Project]().Loaded(ctx, []any{&first, &second, &empty}, "latest_deployment")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 || found[2] != nil || !slices.Equal(idsOf(found[:2]), []int64{newest.ID, only.ID}) || found[0].(*testapp.Deployment).Name != "new" {
		t.Errorf("loaded %v", found)
	}
	if first.LatestDeployment != nil {
		t.Error("the caller's record was changed")
	}

	q := records.Query{Scope: records.Everything, Via: via(t, &first, "latest_deployment"), Columns: []string{"id"}, Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 10}}
	if _, err := records.Of[testapp.Deployment]().List(ctx, q); err == nil {
		t.Error("a relationship of one of many was listed as all of them")
	}
}
