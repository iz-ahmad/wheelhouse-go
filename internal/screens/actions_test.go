package screens_test

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type acted struct {
	resource.Base[testapp.Product]
	actions []action.Action
}

func (a acted) Actions() []action.Action { return a.actions }

// governed is acted with a policy, which makes Can necessary.
type governed struct {
	resource.Base[testapp.Product]
	actions []action.Action
	view    bool
}

func (a governed) Actions() []action.Action { return a.actions }

func (a governed) Policy() policy.Policy {
	p := policy.For[testapp.User, testapp.Product]{AllRecords: true}
	if a.view {
		p.View = func(*testapp.Product) auth.Ability[testapp.User] { return always() }
	}

	return p
}

func always() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return nil }
}

func onProduct(*testapp.Product) auth.Ability[testapp.User] { return always() }

type other struct{ testapp.User }

func (o other) AuthIdentifier() string { return o.User.AuthIdentifier() }

func asOther(*testapp.Product) auth.Ability[other] {
	return func(context.Context, *other) error { return nil }
}

func onOne(context.Context, *testapp.Product, action.Input) (action.Result, error) {
	return action.Result{}, nil
}

func onNone(context.Context, action.Input) (action.Result, error) { return action.Result{}, nil }

func TestEveryMistakeInAnActionSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	publish := action.Each("publish", onOne)
	with := func(nodes ...layout.Node) resource.Resource {
		return acted{actions: []action.Action{publish.Form(nodes...)}}
	}
	declared := func(actions ...action.Action) resource.Resource { return acted{actions: actions} }
	many := func(n int) []action.Action {
		out := make([]action.Action, n)
		for i := range out {
			out[i] = action.Page("a"+strconv.Itoa(i), onNone)
		}

		return out
	}
	fields := make([]layout.Node, 21)
	for i := range fields {
		fields[i] = field.Text("f" + strconv.Itoa(i))
	}

	for _, tt := range []struct {
		resource resource.Resource
		want     string
	}{
		{governed{actions: []action.Action{publish}, view: true}, `Actions: "publish" doesn't say who may run it. Add Can, such as Can(policies.UpdateProduct).`},
		{governed{actions: []action.Action{action.Page("sync", onNone)}, view: true}, `Actions: "sync" doesn't say who may run it.`},
		{governed{actions: []action.Action{publish.Can(onProduct)}}, `Actions: "publish" needs View, which says which records can be acted on. Add View to the policy.`},
		{governed{actions: []action.Action{publish.Can(asOther)}, view: true}, `Actions: "publish" is for the user type screens_test.other, but the panel signs in testapp.User.`},
		{declared(action.Each("publish", func(context.Context, *testapp.Tag, action.Input) (action.Result, error) { return action.Result{}, nil })), `Actions: "publish" is for testapp.Tag, but the resource's model is testapp.Product.`},
		{declared(action.Each("Publish now", onOne)), `Actions: the name "Publish now" can't be used in a URL. Use lowercase words with dashes, such as mark-paid.`},
		{declared(publish, publish), `Actions: two are named "publish". Rename one.`},
		{declared(action.Each("delete", onOne)), `Actions: "delete" is the panel's own. Give it another name.`},
		{declared(many(21)...), `Actions: it has 21 actions, and 20 is the most.`},
		{declared(action.Each[testapp.Product]("publish", nil)), `Actions: "publish" has no function to run.`},
		{declared(action.Page("sync", nil)), `Actions: "sync" has no function to run.`},
		{declared(nil), `Actions: one of them is nil. Remove it.`},
		{declared(publish.Icon("sendd")), `Actions: "publish": Icon: no icon "sendd"`},
		{with(), `Actions: "publish": Form: it has no fields.`},
		{with(fields...), `Actions: "publish": Form: it has 21 fields, and 20 is the most.`},
		{with(field.Text("note"), field.Text("note")), `Actions: "publish": Form: two fields are named "note". Rename one.`},
		{with(field.Text("note").Unique()), `Actions: "publish": Form: field.Text("note") has Unique, which is for a record's form. Remove it.`},
		{with(field.Text("note").ReadOnly()), `Actions: "publish": Form: field.Text("note") has ReadOnly`},
		{with(field.Text("note").OnlyOnCreate()), `Actions: "publish": Form: field.Text("note") has OnlyOnCreate`},
		{with(field.Money("price").Currency("EUR")), `Actions: "publish": Form: field.Money("price") can't be asked for yet. Use field.Decimal.`},
		{with(field.Select("colour")), `Actions: "publish": Form: field.Select("colour") has nothing to choose from. Add Options.`},
		{with(field.Select("colour").Options[any]("red", 2)), `Actions: "publish": Form: field.Select("colour") has options of two types, string and int.`},
		{with(field.Select("colour").Options[any](struct{}{})), `Actions: "publish": Form: field.Select("colour") has options of struct {}`},
		{with(field.BelongsTo("categry")), `Actions: "publish": Form: no relationship "categry" on testapp.Product, did you mean "category"?`},
		{with(field.Text("Note")), `Actions: "publish": Form: "Note" isn't a field name`},
		{with(field.Text("note").Min(1.5)), `Actions: "publish": Form: field.Text("note") has Min(1.5), but a text's length is a whole number.`},
		{acted{actions: []action.Action{action.Page("sync", onNone).Form(field.BelongsTo("nothing"))}}, `Actions: "sync": Form: no relationship "nothing" on testapp.Product`},
	} {
		refused(t, tt.resource, tt.want)
	}
}

// A relationship needs a resource for its model, as in a record's form.
func TestAnActionsRelationshipNeedsItsResource(t *testing.T) {
	t.Parallel()

	refused(t, acted{actions: []action.Action{action.Each("move", onOne).Form(field.BelongsTo("category"))}},
		`Actions: "move": Form: field.BelongsTo("category") needs a resource for testapp.Category`)
}

type actsOnAPointer struct{ resource.Base[testapp.Product] }

func (*actsOnAPointer) Actions() []action.Action { return nil }

type actsOtherwise struct{ resource.Base[testapp.Product] }

func (actsOtherwise) Actions() []string { return nil }

func TestAnActionsMethodGoNeverCallsStopsStartup(t *testing.T) {
	t.Parallel()

	refused(t, actsOnAPointer{}, "Actions is on *actsOnAPointer, but the resource is a actsOnAPointer.")
	refused(t, actsOtherwise{}, "Actions has the wrong signature, so it is never called.", "Actions() []action.Action")
}

func TestActionsAreTiedToTheResource(t *testing.T) {
	t.Parallel()

	archive := action.Each("mark-archived", onOne).Danger().Can(onProduct)
	move := action.Each("move", onOne).Label("Move to category").Single().Can(onProduct).Form(
		field.BelongsTo("category").Required(),
		field.Text("note").Max(20),
		field.Number("stock").Min(0),
		field.Decimal("weight"),
		field.Toggle("tell"),
		field.Date("on"),
		field.DateTime("at"),
		field.Select("colour").Options("red", "blue"),
	)
	sync := action.Page("sync", onNone).Can(func() auth.Ability[testapp.User] { return always() })
	s := build(t, governed{actions: []action.Action{archive, move, sync}, view: true}, resource.Of[testapp.Category]())[0]

	var names, labels []string
	for _, a := range s.Actions {
		names, labels = append(names, a.Name), append(labels, a.Label)
	}
	if !slices.Equal(names, []string{"mark-archived", "move", "sync"}) || !slices.Equal(labels, []string{"Mark archived", "Move to category", "Sync"}) {
		t.Errorf("got %v and %v", names, labels)
	}

	got, ok := s.Action("move")
	if !ok || got.Form == nil {
		t.Fatalf("got %+v", got)
	}
	var fields []string
	for _, f := range got.Form.Fields {
		fields = append(fields, f.Name+" "+f.Label+" "+f.Column.Type.String())
	}
	want := []string{
		"category Category *int64", "note Note string", "stock Stock int64", "weight Weight numeric.Decimal",
		"tell Tell bool", "on On date.Date", "at At time.Time", "colour Colour string",
	}
	if !slices.Equal(fields, want) {
		t.Errorf("got %v", fields)
	}
	if got.Form.Fields[0].Related == nil || got.Form.Fields[0].Related.Slug != "categories" || got.Form.Root.Kind != "stack" {
		t.Errorf("got %+v", got.Form.Fields[0])
	}
	if a, ok := s.Action("mark-archived"); !ok || a.Form != nil || !a.Danger {
		t.Errorf("got %+v", a)
	}
	if _, ok := s.Action("nothing"); ok {
		t.Error("got an action nobody wrote")
	}
	if a, ok := s.Action("sync"); !ok || !a.Page || a.User != reflect.TypeFor[testapp.User]() {
		t.Errorf("got %+v", a)
	}
}
