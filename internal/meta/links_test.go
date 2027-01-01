package meta_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func linked[T any](t *testing.T, relation string) (meta.Link, error) {
	t.Helper()
	m, err := meta.Of(reflect.TypeFor[T]())
	if err != nil {
		t.Fatal(err)
	}

	return meta.LinkOf(m, relation)
}

func TestLinksFollowTheFrameworksNames(t *testing.T) {
	t.Parallel()
	var (
		deployments = reflect.TypeFor[testapp.Deployment]()
		role        = reflect.TypeFor[testapp.Role]()
		memberRole  = reflect.TypeFor[testapp.MemberRole]()
		through     = &meta.Through{Table: "environments", Local: "id", Remote: "environment_id", Trash: true, Element: deployments}
		video       = &meta.Morph{Column: "attachable_type", Value: "video"}
		labelled    = &meta.Morph{Column: "labelable_type", Value: "video"}
		memberRows  = &meta.Join{Table: "member_role", Column: "role_id", Row: reflect.TypeFor[testapp.Membership]()}
	)
	plain := func(kind meta.Kind, related reflect.Type, remote string) meta.Link {
		return meta.Link{Kind: kind, Related: related, Element: related, Local: "id", Remote: remote, Holds: reflect.TypeFor[int64]()}
	}
	with := func(link meta.Link, change func(*meta.Link)) meta.Link {
		change(&link)

		return link
	}
	for _, c := range []struct {
		name string
		of   func(*testing.T, string) (meta.Link, error)
		want meta.Link
	}{
		{"posts", linked[testapp.User], plain(meta.HasMany, reflect.TypeFor[testapp.Post](), "author_id")},
		{"profile", linked[testapp.User], plain(meta.HasOne, reflect.TypeFor[testapp.Profile](), "user_id")},
		{"comments", linked[testapp.Post], plain(meta.HasMany, reflect.TypeFor[testapp.Comment](), "post_id")},
		{"tags", linked[testapp.Post], with(plain(meta.BelongsToMany, reflect.TypeFor[testapp.Tag](), "post_id"), func(l *meta.Link) {
			l.Join, l.Holds = &meta.Join{Table: "post_tag", Column: "tag_id"}, nil
		})},
		{"environments", linked[testapp.Project], plain(meta.HasMany, reflect.TypeFor[testapp.Environment](), "project_id")},
		{"deployments", linked[testapp.Environment], plain(meta.HasMany, deployments, "environment_id")},
		{"deployments", linked[testapp.Project], with(plain(meta.HasManyThrough, deployments, "project_id"), func(l *meta.Link) {
			l.Through = through
		})},
		{"latest_deployment", linked[testapp.Project], with(plain(meta.HasOneThrough, deployments, "project_id"), func(l *meta.Link) {
			l.Through, l.OfMany = through, true
		})},
		{"attachments", linked[testapp.Video], with(plain(meta.MorphMany, reflect.TypeFor[testapp.Attachment](), "attachable_id"), func(l *meta.Link) {
			l.Morph = video
		})},
		{"cover", linked[testapp.Video], with(plain(meta.MorphOne, reflect.TypeFor[testapp.Attachment](), "attachable_id"), func(l *meta.Link) {
			l.Morph = video
		})},
		{"labels", linked[testapp.Video], with(plain(meta.MorphToMany, reflect.TypeFor[testapp.Label](), "labelable_id"), func(l *meta.Link) {
			l.Join, l.Morph, l.Holds = &meta.Join{Table: "labelables", Column: "label_id"}, labelled, nil
		})},
		{"videos", linked[testapp.Label], with(plain(meta.MorphedByMany, reflect.TypeFor[testapp.Video](), "label_id"), func(l *meta.Link) {
			l.Join, l.Morph, l.Holds = &meta.Join{Table: "labelables", Column: "labelable_id"}, labelled, nil
		})},
		{"roles", linked[testapp.Member], with(plain(meta.BelongsToMany, role, "member_id"), func(l *meta.Link) {
			l.Element, l.Join, l.Holds = memberRole, memberRows, nil
		})},
		{"leads", linked[testapp.Member], with(plain(meta.BelongsToMany, role, "member_id"), func(l *meta.Link) {
			l.Element, l.Join, l.Scope, l.Holds = memberRole, memberRows, "Leading", nil
		})},
	} {
		got, err := c.of(t, c.name)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, describe(got), describe(c.want))
		}
	}
	if got := meta.MorphName(reflect.TypeFor[testapp.Video]()); got != model.MorphName[testapp.Video]() {
		t.Errorf("MorphName = %q, the framework's is %q", got, model.MorphName[testapp.Video]())
	}
}

func describe(l meta.Link) string {
	text := fmt.Sprintf("%s %v/%v %s=%s scope=%q of_many=%v", l.Kind, l.Related, l.Element, l.Local, l.Remote, l.Scope, l.OfMany)
	if l.Morph != nil {
		text += fmt.Sprintf(" morph=%+v", *l.Morph)
	}
	if l.Join != nil {
		text += fmt.Sprintf(" join=%+v", *l.Join)
	}
	if l.Through != nil {
		text += fmt.Sprintf(" through=%+v", *l.Through)
	}

	return text
}

type gate struct {
	model.Model
	ID    int64
	Open  []hinge `model:"has_many,scope=Oiled"`
	Bolts []bolt  `model:"has_many_through,through=open.bolts"`
}

type hinge struct {
	model.Model
	ID     int64
	GateID int64
	Bolts  []bolt `model:"has_many"`
}

type bolt struct {
	model.Model
	ID      int64
	HingeID int64
}

func TestALinkSaysWhatItCantRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		of   func(*testing.T, string) (meta.Link, error)
		want string
	}{
		{"nothing", linked[testapp.Project], `testapp.Project has no relationship "nothing"`},
		{"author", linked[testapp.Post], "belongs_to"},
		{"attachable", linked[testapp.Attachment], "morph_to"},
		{"bolts", linked[gate], "scope"},
	} {
		if _, err := c.of(t, c.name); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error = %v, want one holding %q", c.name, err, c.want)
		}
	}
}

// A join row's struct has no key, and its columns are the framework's.
func TestAJoinRowsColumnsAreRead(t *testing.T) {
	t.Parallel()

	row, err := meta.Row(reflect.TypeFor[testapp.Membership]())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range row.Columns {
		names = append(names, c.Name)
	}
	var want []string
	for _, f := range db.Fields(reflect.TypeFor[testapp.Membership]()) {
		want = append(want, f.Column)
	}
	if !slices.Equal(names, want) || !slices.Contains(names, "level") || row.Key.Name != "" {
		t.Errorf("got %v with the key %q", names, row.Key.Name)
	}
}
