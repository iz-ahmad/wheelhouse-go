package screens_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type columned[T any] struct {
	resource.Base[T]
	columns []column.Column
}

func (c columned[T]) Table() []column.Column { return c.columns }

// withNames is a resource whose list shows a sortable name and the columns.
func withNames[T any](name string, columns ...column.Column) columned[T] {
	return columned[T]{columns: append([]column.Column{column.Text(name).Sortable()}, columns...)}
}

type shownTags struct{ resource.Base[testapp.Tag] }

func (shownTags) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{ViewAny: anyone, Scope: func(_ context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] {
		return q.Where("name", "!=", "hidden")
	}}
}

type shownProfiles struct{ resource.Base[testapp.Profile] }

func (shownProfiles) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Profile]{ViewAny: anyone, Scope: func(_ context.Context, q *model.Builder[testapp.Profile]) *model.Builder[testapp.Profile] {
		return q.Where("bio", "!=", "secret")
	}}
}

type refusedTags struct{ resource.Base[testapp.Tag] }

func (refusedTags) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{ViewAny: nobody, AllRecords: true}
}

func attachTags(t *testing.T, a app, post *testapp.Post, names ...string) {
	t.Helper()

	for _, name := range names {
		tag := &testapp.Tag{Name: name}
		create(t, a, tag)
		if err := db.Table("post_tag").Insert(a.ctx, db.Values{"post_id": post.ID, "tag_id": tag.ID}); err != nil {
			t.Fatal(err)
		}
	}
}

func titled(title string) *testapp.Post {
	return &testapp.Post{TeamID: 1, AuthorID: 1, Title: title, Price: testapp.Money{Amount: 1, Currency: "EUR"}}
}

func reads(t *testing.T, a app, s *screens.Screen, sort, name string, want ...string) {
	t.Helper()

	if got := values(list(t, a, s, screens.Request{Sort: sort}), name); !slices.Equal(got, want) {
		t.Errorf("%s: got %q, want %q", name, got, want)
	}
}

func TestAToOneColumnShowsTheRelatedValue(t *testing.T) {
	t.Parallel()

	a := start(t)
	first, second, third := &testapp.User{Name: "a", Email: "a@x.test"}, &testapp.User{Name: "b", Email: "b@x.test"}, &testapp.User{Name: "c", Email: "c@x.test"}
	create(t, a, first, second, third)
	create(t, a, &testapp.Profile{UserID: first.ID, Bio: "writer"}, &testapp.Profile{UserID: third.ID, Bio: "secret"})
	users := build(t, withNames[testapp.User]("name", column.Text("profile.bio")), shownProfiles{})[0]
	reads(t, a, users, "name", "profile.bio", "writer", "-", "-")
	if label := users.Columns[1].Label; label != "Profile bio" {
		t.Errorf("label %q", label)
	}

	busy, idle := &testapp.Project{TeamID: 1, Name: "a"}, &testapp.Project{TeamID: 1, Name: "b"}
	create(t, a, busy, idle)
	live, other := &testapp.Environment{ProjectID: busy.ID, Name: "live"}, &testapp.Environment{ProjectID: idle.ID, Name: "live"}
	create(t, a, live, other)
	gone := date.Now(a.ctx)
	create(t, a,
		&testapp.Deployment{EnvironmentID: live.ID, Name: "first"},
		&testapp.Deployment{EnvironmentID: live.ID, Name: "second"},
		&testapp.Deployment{EnvironmentID: other.ID, Name: "binned", DeletedAt: &gone},
	)
	projects := build(t, withNames[testapp.Project]("name", column.Text("latest_deployment.name")), resource.Of[testapp.Deployment]())[0]
	reads(t, a, projects, "name", "latest_deployment.name", "second", "-")

	clip, still := &testapp.Video{Title: "a"}, &testapp.Video{Title: "b"}
	create(t, a, clip, still)
	create(t, a,
		&testapp.Attachment{AttachableType: "video", AttachableID: clip.ID, Name: "poster"},
		&testapp.Attachment{AttachableType: "post", AttachableID: still.ID, Name: "not a cover"},
	)
	videos := build(t, withNames[testapp.Video]("title", column.Text("cover.name")), resource.Of[testapp.Attachment]())[0]
	reads(t, a, videos, "title", "cover.name", "poster", "-")
}

func TestAToManyColumnNamesAFewAndCounts(t *testing.T) {
	t.Parallel()

	a := start(t)
	many, mixed, five, none := titled("a"), titled("b"), titled("c"), titled("d")
	create(t, a, many, mixed, five, none)
	attachTags(t, a, many, "t1", "t2", "t3", "t4", "t5", "t6", "t7")
	attachTags(t, a, mixed, "hidden", "u1")
	attachTags(t, a, five, "v1", "v2", "v3", "hidden", "v4", "v5")
	posts := withNames[testapp.Post]("title", column.Text("tags.name"))

	scoped := build(t, posts, shownTags{})[0]
	reads(t, a, scoped, "title", "tags.name", "t1, t2, t3, t4, t5 +2 more", "u1", "v1, v2, v3, v4, v5", "-")
	if label := scoped.Columns[1].Label; label != "Tags" {
		t.Errorf("label %q", label)
	}

	reads(t, a, build(t, posts, refusedTags{})[0], "title", "tags.name", "-", "-", "-", "-")

	rows := exported(t, a, scoped, screens.Export{Request: screens.Request{Sort: "title"}})
	if got := down(rows, 1); !slices.Equal(got, []string{"t1, t2, t3, t4, t5 +2 more", "u1", "v1, v2, v3, v4, v5", ""}) {
		t.Errorf("exported %q", got)
	}
}

type leadingMember struct {
	model.Model
	ID    int64
	Name  string
	Roles []testapp.Role `model:"belongs_to_many,table=member_role,parent_column=member_id,related_column=role_id,scope=Leading"`
}

func (leadingMember) TableName() string { return "members" }

func TestEveryKindOfRelationshipCanBeAColumn(t *testing.T) {
	t.Parallel()

	a := start(t)
	project := &testapp.Project{TeamID: 1, Name: "site"}
	create(t, a, project)
	gone := date.Now(a.ctx)
	live, binned := &testapp.Environment{ProjectID: project.ID, Name: "live"}, &testapp.Environment{ProjectID: project.ID, Name: "old", DeletedAt: &gone}
	create(t, a, live, binned)
	create(t, a,
		&testapp.Deployment{EnvironmentID: live.ID, Name: "one"},
		&testapp.Deployment{EnvironmentID: live.ID, Name: "dropped", DeletedAt: &gone},
		&testapp.Deployment{EnvironmentID: binned.ID, Name: "orphaned"},
		&testapp.Deployment{EnvironmentID: live.ID, Name: "two"},
	)
	projects := build(t, withNames[testapp.Project]("name", column.Text("environments.name"), column.Text("deployments.name")),
		resource.Of[testapp.Environment](), resource.Of[testapp.Deployment]())[0]
	reads(t, a, projects, "name", "environments.name", "live")
	reads(t, a, projects, "name", "deployments.name", "one, two")

	video := &testapp.Video{Title: "clip"}
	label := &testapp.Label{Name: "news"}
	create(t, a, video)
	create(t, a, label)
	create(t, a,
		&testapp.Attachment{AttachableType: "video", AttachableID: video.ID, Name: "captions"},
		&testapp.Attachment{AttachableType: "post", AttachableID: video.ID, Name: "elsewhere"},
	)
	for _, kind := range []string{"video", "post"} {
		other := &testapp.Label{Name: "for a " + kind}
		create(t, a, other)
		if err := db.Table("labelables").Insert(a.ctx, db.Values{"label_id": other.ID, "labelable_id": video.ID, "labelable_type": kind}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Table("labelables").Insert(a.ctx, db.Values{"label_id": label.ID, "labelable_id": video.ID, "labelable_type": "video"}); err != nil {
		t.Fatal(err)
	}
	videos := build(t, withNames[testapp.Video]("title", column.Text("attachments.name"), column.Text("labels.name")),
		resource.Of[testapp.Attachment](), resource.Of[testapp.Label]())[0]
	reads(t, a, videos, "title", "attachments.name", "captions")
	reads(t, a, videos, "title", "labels.name", "news, for a video")

	labels := build(t, withNames[testapp.Label]("name", column.Text("videos.title")), resource.Of[testapp.Video]())[0]
	reads(t, a, labels, "name", "videos.title", "-", "clip", "clip")

	member := &testapp.Member{Name: "ann"}
	create(t, a, member)
	for name, level := range map[string]string{"editor": "lead", "writer": "member"} {
		role := &testapp.Role{Name: name}
		create(t, a, role)
		if err := db.Table("member_role").Insert(a.ctx, db.Values{"member_id": member.ID, "role_id": role.ID, "level": level}); err != nil {
			t.Fatal(err)
		}
	}
	members := build(t, withNames[leadingMember]("name", column.Text("roles.name")), resource.Of[testapp.Role]())[0]
	reads(t, a, members, "name", "roles.name", "editor")
}

func TestRelationColumnsNeedNoQueryPerRow(t *testing.T) {
	t.Parallel()

	a := start(t)
	author := &testapp.User{Name: "a", Email: "a@x.test"}
	create(t, a, author)
	posts := build(t, withNames[testapp.Post]("title", column.Text("tags.name"), column.Text("comments.body")),
		shownTags{}, resource.Of[testapp.Comment]())[0]
	users := build(t, withNames[testapp.User]("name", column.Text("profile.bio"), column.Text("posts.title")),
		resource.Of[testapp.Profile](), resource.Of[testapp.Post]())[0]
	add := func(from, to int) {
		for i := from; i < to; i++ {
			post := titled(strconv.Itoa(i))
			post.AuthorID = author.ID
			create(t, a, post)
			attachTags(t, a, post, "x"+strconv.Itoa(i))
			create(t, a, &testapp.Comment{PostID: post.ID, Body: "c"})
			user := &testapp.User{Name: "u" + strconv.Itoa(i), Email: strconv.Itoa(i) + "@x.test"}
			create(t, a, user)
			create(t, a, &testapp.Profile{UserID: user.ID, Bio: "b"})
		}
	}
	// The author, who has the posts, stays on the first page.
	count := func(s *screens.Screen, sort string) int {
		*a.sql = nil
		list(t, a, s, screens.Request{Sort: sort})

		return len(*a.sql)
	}

	add(0, 1)
	one := []int{count(posts, "title"), count(users, "name")}
	add(1, 25)
	all := []int{count(posts, "title"), count(users, "name")}

	if !slices.Equal(one, all) {
		t.Errorf("one row took %v statements and 25 took %v:\n%s", one, all, strings.Join(*a.sql, "\n"))
	}
}

func TestWhatARelationColumnCantDo(t *testing.T) {
	t.Parallel()

	tags := resource.Of[testapp.Tag]()
	for name, tt := range map[string]struct {
		columns []column.Column
		want    []string
	}{
		"sorted":        {[]column.Column{column.Text("tags.name").Sortable()}, []string{"tags.name", "sorted", "Remove Sortable"}},
		"searched":      {[]column.Column{column.Text("tags.name").Searchable()}, []string{"tags.name", "searched", "Remove Searchable"}},
		"totalled":      {[]column.Column{column.Number("tags.id").Sum()}, []string{"tags.id", "total"}},
		"edited":        {[]column.Column{column.Text("tags.name").Editable()}, []string{"tags.name", "Remove Editable"}},
		"not as a list": {[]column.Column{column.Number("tags.id")}, []string{"tags.id", "column.Text"}},
		"no column":     {[]column.Column{column.Text("tags.nam")}, []string{`"nam"`, `"name"`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			refusedTogether(t, []resource.Resource{withNames[testapp.Post]("title", tt.columns...), tags}, tt.want...)
		})
	}
	refused(t, withNames[testapp.Post]("title", column.Text("tags.name")), "tags.name", "testapp.Tag has no resource", "Config.Resources")
	refused(t, withNames[testapp.User]("name", column.Text("profile.bio")), "profile.bio", "testapp.Profile has no resource")
	refused(t, withNames[testapp.Attachment]("name", column.Text("attachable.name")), "morph_to")
}

type family struct {
	model.Model
	ID       int64
	FamilyID *int64
	Name     string
	Families []family `model:"has_many"`
}

// Its foreign key has the name of a column of its own, which is not what the
// relationship is read by.
func TestAManyColumnIsNoFilter(t *testing.T) {
	t.Parallel()

	built := build(t, withNames[family]("name", column.Text("families.name")))[0]

	for _, f := range built.Filters {
		if f.Name == "families" {
			t.Errorf("filter %+v", f)
		}
	}
	for _, c := range built.Conditions {
		if c.Name == "families" && (c.Relation != nil || c.ForeignKey != "family_id") {
			t.Errorf("condition %+v", c)
		}
	}
}

type postPage struct{ resource.Base[testapp.Post] }

func (postPage) Detail() layout.Node {
	return layout.Stack(column.Text("title"), column.Text("tags.name"))
}

func TestADetailPageNamesRelatedRecords(t *testing.T) {
	t.Parallel()

	a := start(t)
	post := titled("a")
	create(t, a, post)
	attachTags(t, a, post, "t1", "t2", "t3", "t4", "t5", "t6")

	got, err := build(t, postPage{}, resource.Of[testapp.Tag]())[0].Record(a.ctx, strconv.FormatInt(post.ID, 10))
	if err != nil {
		t.Fatal(err)
	}

	if value := got.Cells["tags.name"].Value; value == nil || *value != "t1, t2, t3, t4, t5 +1 more" {
		t.Errorf("got %+v", got.Cells["tags.name"])
	}
}
