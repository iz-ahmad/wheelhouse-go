package screens_test

import (
	"slices"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/relation"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func tables(s *screens.Screen) []string {
	var names []string
	for _, table := range s.Tables {
		names = append(names, table.Name)
	}

	return names
}

func tableOf(t *testing.T, s *screens.Screen, name string) screens.Table {
	t.Helper()

	table, ok := s.Table(name)
	if !ok {
		t.Fatalf("%s has no table %q: %v", s.Slug, name, tables(s))
	}

	return table
}

func TestTablesAreDerivedFromTheModel(t *testing.T) {
	t.Parallel()

	built := build(t, resource.Of[testapp.Project](), resource.Of[testapp.Environment](), resource.Of[testapp.Deployment]())
	project := built[0]
	if got := tables(project); !slices.Equal(got, []string{"environments", "deployments"}) {
		t.Fatalf("got %v", got)
	}
	environments := tableOf(t, project, "environments")
	if environments.Label != "Environments" || environments.Of != built[1] || !environments.Creates || environments.Links {
		t.Errorf("got %+v", environments)
	}
	if deployments := tableOf(t, project, "deployments"); deployments.Creates || deployments.Links {
		t.Errorf("a through relationship can't be written: %+v", deployments)
	}

	if got := tables(build(t, resource.Of[testapp.Project](), resource.Of[testapp.Environment]())[0]); !slices.Equal(got, []string{"environments"}) {
		t.Errorf("without a resource for deployments: got %v", got)
	}
}

type keeper struct {
	model.Model
	ID    int64
	Name  string
	Notes []testapp.Comment `model:"has_many,foreign_key=post_id" json:"-"`
}

func TestAHiddenRelationshipGetsNoTable(t *testing.T) {
	t.Parallel()

	if got := tables(build(t, resource.Of[keeper](), resource.Of[testapp.Comment]())[0]); got != nil {
		t.Errorf("got %v", got)
	}
}

func TestManyToManyTables(t *testing.T) {
	t.Parallel()

	member := build(t, resource.Of[testapp.Member](), resource.Of[testapp.Role]())[0]
	// Only a join row with columns of its own needs a table to show them.
	if got := tables(member); !slices.Equal(got, []string{"roles", "leads"}) {
		t.Fatalf("got %v", got)
	}
	if roles := tableOf(t, member, "roles"); !roles.Links || !roles.Creates || roles.Hidden != nil || roles.Fixed != nil {
		t.Errorf("got %+v", roles)
	}
	// A scope could leave the new record out of the table.
	if leads := tableOf(t, member, "leads"); leads.Creates {
		t.Errorf("got %+v", leads)
	}
	if got := tables(build(t, resource.Of[testapp.Post](), resource.Of[testapp.Tag]())[0]); got != nil {
		t.Errorf("a plain many-to-many is a picker: got %v", got)
	}
	named := build(t, postTags{}, resource.Of[testapp.Tag]())[0]
	if tags := tableOf(t, named, "tags"); !tags.Links {
		t.Errorf("got %+v", tags)
	}
}

type postTags struct{ resource.Base[testapp.Post] }

func (postTags) Relations() []relation.Relation { return []relation.Relation{relation.Of("tags")} }

type reordered struct{ resource.Base[testapp.Project] }

func (reordered) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("deployments"), relation.Of("environments").Label("Stages").ReadOnly()}
}

type bare struct{ resource.Base[testapp.Project] }

func (bare) Relations() []relation.Relation { return []relation.Relation{} }

func TestRelationsReplaceTheDerived(t *testing.T) {
	t.Parallel()

	project := build(t, reordered{}, resource.Of[testapp.Environment](), resource.Of[testapp.Deployment]())[0]
	if got := tables(project); !slices.Equal(got, []string{"deployments", "environments"}) {
		t.Fatalf("got %v", got)
	}
	if stages := tableOf(t, project, "environments"); stages.Label != "Stages" || stages.Creates {
		t.Errorf("got %+v", stages)
	}
}

func TestNoRelations(t *testing.T) {
	t.Parallel()

	if got := tables(build(t, bare{}, resource.Of[testapp.Environment]())[0]); got != nil {
		t.Errorf("got %v", got)
	}
}

func TestWhatATableHidesAndFills(t *testing.T) {
	t.Parallel()

	built := build(t, resource.Of[testapp.User](), resource.Of[testapp.Post]())
	posts := tableOf(t, built[0], "posts")
	if !slices.Equal(posts.Hidden, []string{"author.name"}) || !slices.Equal(posts.Fixed, []string{"author"}) {
		t.Errorf("hidden %v, fixed %v", posts.Hidden, posts.Fixed)
	}

	// Only a written form asks for the columns of a polymorphic key.
	built = build(t, resource.Of[testapp.Video](), morphKeys{})
	attachments := tableOf(t, built[0], "attachments")
	if !slices.Equal(attachments.Fixed, []string{"attachable_type", "attachable_id"}) {
		t.Errorf("fixed %v", attachments.Fixed)
	}
	// The column that names the parent says nothing under it, however it is written.
	for _, c := range built[1].Columns {
		if points := c.Name == "attachable_type" || c.Name == "attachable_id"; points != slices.Contains(attachments.Hidden, c.Name) {
			t.Errorf("column %s, hidden %v", c.Name, attachments.Hidden)
		}
	}
	if !attachments.Creates {
		t.Error("nothing can be attached to a video")
	}

	derived := tableOf(t, build(t, resource.Of[testapp.Video](), resource.Of[testapp.Attachment]())[0], "attachments")
	if !slices.Equal(derived.Hidden, []string{"attachable"}) {
		t.Errorf("hidden %v", derived.Hidden)
	}

	// A form without the parent's key still makes a record through the table.
	built = build(t, resource.Of[testapp.Project](), narrowForm{})
	if environments := tableOf(t, built[0], "environments"); !environments.Creates || environments.Fixed != nil {
		t.Errorf("got %+v, and on its own page it can't be created: %q", environments, built[1].CreateOff)
	}
}

type narrowForm struct {
	resource.Base[testapp.Environment]
}

func (narrowForm) Form() layout.Node { return layout.Stack(field.Text("name")) }

type mistaken struct {
	resource.Base[testapp.Post]
	name string
	more []relation.Relation
}

func (m mistaken) Relations() []relation.Relation {
	return append([]relation.Relation{relation.Of(m.name)}, m.more...)
}

func TestEveryMistakeInARelationSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	refused(t, mistaken{name: "comment"}, `Relations: no relationship "comment" on testapp.Post, did you mean "comments"?`)
	refused(t, mistaken{name: "author"}, "belongs_to", "as a field or a column")
	refused(t, mistaken{name: "comments"}, "testapp.Comment has no resource", "Config.Resources")
	refused(t, mistaken{name: "comments", more: []relation.Relation{relation.Of("comments")}}, `"comments" is listed twice`)
	refusedTogether(t, []resource.Resource{mistaken{name: "comments", more: []relation.Relation{relation.Of("tags").Label("x")}}, resource.Of[testapp.Comment]()},
		"testapp.Tag has no resource")
	refusedTogether(t, []resource.Resource{pivoted{}, resource.Of[testapp.Comment]()}, "Pivot is for a relationship with a join table")
	refusedTogether(t, []resource.Resource{latest{}, resource.Of[testapp.Deployment]()}, "picks one of many")
}

type pivoted struct{ resource.Base[testapp.Post] }

func (pivoted) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("comments").Pivot(field.Text("note"))}
}

type latest struct{ resource.Base[testapp.Project] }

func (latest) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("latest_deployment")}
}

type morphKeys struct {
	resource.Base[testapp.Attachment]
}

func (morphKeys) Form() layout.Node {
	return layout.Stack(field.Text("attachable_type"), field.Number("attachable_id"), field.Text("name"))
}

func (morphKeys) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("attachable_type"), column.Number("attachable_id")}
}
