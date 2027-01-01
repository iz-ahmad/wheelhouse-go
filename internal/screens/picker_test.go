package screens_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type picking struct {
	resource.Base[testapp.Member]
	fields []layout.Node
}

func (p picking) Form() layout.Node {
	return layout.Stack(append([]layout.Node{field.Text("name")}, p.fields...)...)
}

type signed struct {
	testapp.Role
	Join struct{ Signature string } `model:"join"`
}

type signingMember struct {
	model.Model
	ID    int64
	Name  string
	Roles []signed `model:"belongs_to_many,table=member_role,parent_column=member_id,related_column=role_id"`
}

type signingMembers struct{ resource.Base[signingMember] }

func (signingMembers) Form() layout.Node { return layout.Stack(field.BelongsToMany("roles")) }

func TestEveryMistakeInAPickerSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	roles := resource.Of[testapp.Role]()
	for name, tt := range map[string]struct {
		fields []layout.Node
		want   []string
	}{
		"no relationship":     {[]layout.Node{field.BelongsToMany("rolez")}, []string{"rolez", "roles"}},
		"a scope":             {[]layout.Node{field.BelongsToMany("leads")}, []string{"scope=", "table"}},
		"options":             {[]layout.Node{field.BelongsToMany("roles").Unique()}, []string{"Unique", "Remove it"}},
		"a default":           {[]layout.Node{field.BelongsToMany("roles").Default(1)}, []string{"Default", "Remove it"}},
		"twice":               {[]layout.Node{field.BelongsToMany("roles"), field.BelongsToMany("roles")}, []string{`"roles"`, "Remove one"}},
		"read by a condition": {[]layout.Node{field.BelongsToMany("roles"), field.Text("name").VisibleWhen(cond.Eq("roles", "x"))}, []string{"roles", "list"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			refusedTogether(t, []resource.Resource{picking{fields: tt.fields}, roles}, tt.want...)
		})
	}
	refused(t, picking{fields: []layout.Node{field.BelongsToMany("roles")}}, "resource for testapp.Role", "Config.Resources")
	refusedTogether(t, []resource.Resource{signingMembers{}, roles}, "signature", "table")
	refusedTogether(t, []resource.Resource{pickingAction{}, roles}, "BelongsToMany", "record's form")
}

type pickingAction struct{ resource.Base[testapp.Member] }

func (pickingAction) Actions() []action.Action {
	run := func(context.Context, action.Input) (action.Result, error) { return action.Result{}, nil }

	return []action.Action{action.Page("grant", run).Form(field.BelongsToMany("roles"))}
}

type environmentMember struct {
	model.Model
	ID           int64
	Name         string
	Environments []testapp.Environment `model:"belongs_to_many,table=member_role,parent_column=member_id,related_column=role_id"`
}

func (environmentMember) TableName() string { return "members" }

func TestBelongsToManyIsDerived(t *testing.T) {
	t.Parallel()

	environments := resource.Of[testapp.Environment]()
	for name, tt := range map[string]struct {
		all  []resource.Resource
		want []string
	}{
		"with a resource": {[]resource.Resource{resource.Of[environmentMember](), environments}, []string{"name", "environments"}},
		"without one":     {[]resource.Resource{resource.Of[environmentMember]()}, []string{"name"}},
		"left out":        {[]resource.Resource{resource.Of[environmentMember]().Except("environments"), environments}, []string{"name"}},
		// Its join row has a column, so it has a table instead.
		"with join columns": {[]resource.Resource{resource.Of[testapp.Member](), resource.Of[testapp.Role]()}, []string{"name"}},
	} {
		var found problems.List
		built := screens.Build(tt.all, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
		if err := found.Err(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got []string
		for _, f := range built[0].Form.Fields {
			got = append(got, f.Name)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: fields %v, want %v", name, got, tt.want)
		}
	}
}
