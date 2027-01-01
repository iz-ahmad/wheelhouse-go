package screens_test

import (
	"slices"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/relation"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type joinFields struct {
	resource.Base[testapp.Member]
	fields []field.Field
}

func (j joinFields) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("roles").Pivot(j.fields...)}
}

func TestAJoinRowsFormIsDerivedFromItsStruct(t *testing.T) {
	t.Parallel()

	member := build(t, resource.Of[testapp.Member](), resource.Of[testapp.Role]())[0]
	pivot := tableOf(t, member, "roles").Pivot
	if pivot == nil {
		t.Fatal("no form for the join row")
	}
	var fields, columns []string
	for _, f := range pivot.Form.Fields {
		fields = append(fields, f.Name)
	}
	for _, c := range pivot.Columns {
		columns = append(columns, c.Name)
	}
	// The keys and the timestamps are the framework's.
	if !slices.Equal(fields, []string{"level"}) || !slices.Equal(columns, []string{"pivot.level"}) {
		t.Errorf("got fields %v and columns %v", fields, columns)
	}
}

func TestEveryMistakeInAJoinRowsFormSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		field field.Field
		want  []string
	}{
		"unique":     {field.Text("level").Unique(), []string{`"roles"`, "Unique", "Remove it"}},
		"no column":  {field.Text("lvl"), []string{"lvl", "level"}},
		"a key":      {field.Number("role_id"), []string{"role_id", "join table"}},
		"belongs to": {field.BelongsTo("role"), []string{"BelongsTo", "join row"}},
		"wrong kind": {field.Toggle("level"), []string{"field.Toggle", "a bool"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			refusedTogether(t, []resource.Resource{joinFields{fields: []field.Field{tt.field}}, resource.Of[testapp.Role]()}, tt.want...)
		})
	}
}

type seatCard struct {
	Card  string
	Level string `db:",default"`
}

type seatedRole struct {
	testapp.Role
	Join seatCard `model:"join"`
}

type seatingMember struct {
	model.Model
	ID    int64
	Name  string
	Roles []seatedRole `model:"belongs_to_many,table=member_role,parent_column=member_id,related_column=role_id"`
}

type seating struct {
	resource.Base[seatingMember]
	roles relation.Relation
}

func (s seating) Relations() []relation.Relation { return []relation.Relation{s.roles} }

func TestAJoinRowsFormHasWhatANewLinkNeeds(t *testing.T) {
	t.Parallel()

	roles := resource.Of[testapp.Role]()
	refusedTogether(t, []resource.Resource{seating{roles: relation.Of("roles").Pivot(field.Text("level"))}, roles},
		"Relations: roles", "card", "Add it to Pivot")
	// Without Attach nothing has to be filled.
	build(t, seating{roles: relation.Of("roles").Pivot(field.Text("level")).ReadOnly()}, roles)
	build(t, seating{roles: relation.Of("roles").Pivot(field.Text("card").Required())}, roles)
}
