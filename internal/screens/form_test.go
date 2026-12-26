package screens_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation/rule"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type products struct {
	resource.Base[testapp.Product]
	form layout.Node
}

func (p products) Form() layout.Node { return p.form }

type posts struct {
	resource.Base[testapp.Post]
	form layout.Node
}

func (p posts) Form() layout.Node { return p.form }

func inForm(nodes ...layout.Node) products { return products{form: layout.Stack(nodes...)} }

func TestEveryMistakeInAFormSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	name := field.Text("name")
	for _, tt := range []struct {
		form products
		want string
	}{
		{inForm(field.Text("nme")), `Form: no column "nme" on testapp.Product, did you mean "name"?`},
		{inForm(field.BelongsTo("categry")), `Form: no relationship "categry" on testapp.Product, did you mean "category"?`},
		{inForm(field.Money("prise")), `Form: no column "prise" on testapp.Product, did you mean "price"?`},
		{inForm(name, name), `Form: "name" is used twice. Remove one.`},
		{inForm(field.Money("price"), field.Number("price_amount")), `Form: "price" is used twice. Remove one.`},
		{inForm(field.Text("api_token")), `Form: "api_token" holds a secret, so the panel never shows it. Remove it.`},
		{inForm(field.DateTime("created_at")), `Form: field.DateTime("created_at") is never written. Add ReadOnly to show it.`},
		{inForm(field.Number("id")), `Form: field.Number("id") is never written. Add ReadOnly to show it.`},
		{inForm(field.Number("name")), `Form: field.Number("name") needs an integer or a float, but Name is a string. Use field.Text.`},
		{inForm(field.Text("stock")), `Form: field.Text("stock") needs a string, but Stock is an int64. Use field.Number.`},
		{inForm(field.Text("price")), `Form: field.Text("price") needs a string, but Price is a money struct. Use field.Money.`},
		{inForm(field.Toggle("status")), `Form: field.Toggle("status") needs a bool, but Status is a testapp.Status. Use field.Select.`},
		{inForm(field.Number("category_id")), `Form: field.Number("category_id") is the key of the "category" relationship. Use field.BelongsTo("category").`},
		{inForm(field.Money("stock")), `Form: field.Money("stock") needs its currency. Add one, such as Currency("EUR").`},
		{inForm(field.Money("stock").Currency("EUR", "USD")), `Form: field.Money("stock") needs its currency. Add one, such as Currency("EUR").`},
		{inForm(field.Money("price").Currency("eur")), `Form: field.Money("price") has the currency "eur". Write its three-letter code, such as "EUR".`},
		{inForm(field.Select("stock")), `Form: field.Select("stock") has nothing to choose from. Add Options, or give int64 an Options method.`},
		{inForm(field.Select("status").Options(1)), `Form: field.Select("status") has the option 1, which isn't a testapp.Status.`},
		{inForm(field.Select("status").Labels(map[any]string{2: "Two"})), `Form: field.Select("status") has a label for 2, which isn't a testapp.Status.`},
		{inForm(field.Select("status").Default(true)), `Form: field.Select("status") has the default true, which isn't a testapp.Status.`},
		{inForm(field.Money("price").Default(5)), `Form: field.Money("price") has a default that isn't a numeric.Decimal. Write it in whole units, such as numeric.MustParse("9.95").`},
		{inForm(field.Toggle("active").Max(1)), `Form: field.Toggle("active") has Max, which doesn't fit a toggle. Remove it.`},
		{inForm(field.Number("stock").Regex("a", "b")), `Form: field.Number("stock") has Regex, which doesn't fit a number. Remove it.`},
		{inForm(field.Money("price").Unique()), `Form: field.Money("price") has Unique, which doesn't fit a money. Remove it.`},
		{inForm(name.Currency("EUR")), `Form: field.Text("name") has Currency, which doesn't fit a text. Remove it.`},
		{inForm(name.Cents()), `Form: field.Text("name") has Cents, which doesn't fit a text. Remove it.`},
		{inForm(name.Options("a")), `Form: field.Text("name") has Options, which doesn't fit a text. Remove it.`},
		{inForm(name.Regex("[", "m")), `Form: field.Text("name") has the pattern "[", which doesn't compile. Fix it.`},
		{inForm(name.Max(2.5)), `Form: field.Text("name") has Max(2.5), but a text's length is a whole number.`},
		{inForm(name.ReadOnly().Required()), `Form: field.Text("name") is ReadOnly and has Required. Remove one of them.`},
		{inForm(name.ReadOnly().OnlyOnCreate()), `Form: field.Text("name") is ReadOnly and has OnlyOnCreate. Remove one of them.`},
		{inForm(name.ReadOnly().Default("x")), `Form: field.Text("name") is ReadOnly and has Default. Remove one of them.`},
		{inForm(name.ReadOnly().Rules(rule.Alpha)), `Form: field.Text("name") is ReadOnly and has Rules. Remove one of them.`},
		{inForm(field.Money("stock").ReadOnly()), `Form: field.Money("stock") needs its currency. Add one, such as Currency("EUR").`},
		{inForm(field.Money("stock").ReadOnly().Currency("EUR", "JPY")), `Form: field.Money("stock") needs its currency. Add one, such as Currency("EUR").`},
		{inForm(name.VisibleWhen(cond.Eq("status", "liev")), field.Select("status")),
			`Form: field.Text("name") has a condition on "status" with "liev", which isn't one of its options.`},
		{inForm(name.VisibleWhen(cond.In("status", []testapp.Status{testapp.Live})), field.Select("status")),
			`Form: field.Text("name") has a condition on "status" with []testapp.Status{"live"}, which isn't a testapp.Status.`},
		{inForm(name.VisibleWhen(cond.Eq("stock", "many")), field.Number("stock")),
			`Form: field.Text("name") has a condition on "stock" with "many", which isn't an int64.`},
		{inForm(name.VisibleWhen(cond.Eq("active", "yes")), field.Toggle("active")),
			`Form: field.Text("name") has a condition on "active" with "yes", which isn't a bool.`},
		{inForm(name.VisibleWhen(cond.Not(cond.Gt("price", "cheap"))), field.Money("price")),
			`Form: field.Text("name") has a condition on "price" with "cheap", which isn't an amount.`},
		{inForm(name.VisibleWhen(cond.Gt("released_on", "soon")), field.Date("released_on")),
			`Form: field.Text("name") has a condition on "released_on" with "soon", which isn't a date.`},
		{inForm(name.VisibleWhen(cond.Eq("colour", "red"))), `Form: field.Text("name") is shown by a condition on "colour", which isn't a field of the form.`},
		{inForm(name.VisibleWhen(cond.Eq("name", "x"))), `Form: field.Text("name") is shown by a condition on itself.`},
		{inForm(name.VisibleWhen(cond.Eq("stock", 1)), field.Number("stock").VisibleWhen(cond.Eq("name", "x"))),
			`Form: the conditions of "name", "stock" go in a circle. Break it.`},
		{inForm(layout.Grid(2, layout.Side(name))), `Form: layout.Side goes only directly in the form's outermost layout.Stack.`},
		{products{form: layout.Side(name)}, `Form: layout.Side goes only directly in the form's outermost layout.Stack.`},
		{inForm(layout.Grid(5, name)), `Form: layout.Grid(5, …) has 1 to 4 columns.`},
		{inForm(name, layout.Section("Empty")), `Form: a layout.Section has nothing in it. Add a field, or remove it.`},
		{products{form: layout.Tabs(layout.Tab("A", name), layout.Tab("A", field.Number("stock")))}, `Form: two tabs are titled "A". Rename one.`},
		{inForm(), `Form: it has no fields. Add one, or remove the method.`},
	} {
		refused(t, tt.form, tt.want)
	}
	refused(t, posts{form: field.BelongsTo("tags")},
		`Form: field.BelongsTo("tags") is a belongs_to_many relationship, and only belongs_to is supported.`)
	refused(t, posts{form: field.BelongsTo("author")},
		`Form: field.BelongsTo("author") needs a resource for testapp.User, whose policy decides what can be picked. Add resource.Of[testapp.User]() to Config.Resources.`)
}

type wrongForm struct{ resource.Base[testapp.Tag] }

func (wrongForm) Form() field.Field { return field.Text("name") }

func TestAFormWithTheWrongSignatureIsReported(t *testing.T) {
	t.Parallel()

	refused(t, wrongForm{}, "Form has the wrong signature, so it is never called. Write: func (wrongForm) Form() layout.Node")
}

func TestAGoodFormTiesToTheModel(t *testing.T) {
	t.Parallel()

	form := products{form: layout.Stack(
		layout.Grid(2,
			field.Text("name").Required(),
			field.BelongsTo("category"),
			field.Select("status"),
			field.Money("price").Currency("EUR", "USD"),
			field.Decimal("weight").VisibleWhen(cond.And(cond.Eq("status", testapp.Live), cond.Gt("price", 5))),
		),
		layout.Side(field.DateTime("created_at").ReadOnly().Label("Added"), field.Date("released_on")),
	)}
	built := build(t, form, resource.Of[testapp.Category]())
	s := built[0]

	var names []string
	byName := map[string]screens.Field{}
	for _, f := range s.Form.Fields {
		names = append(names, f.Name+":"+f.Label)
		byName[f.Name] = f
	}
	want := []string{"name:Name", "category:Category", "status:Status", "price:Price", "weight:Weight", "created_at:Added", "released_on:Released on"}
	if !slices.Equal(names, want) {
		t.Errorf("got %v", names)
	}
	if f := byName["price"]; f.Column.Name != "price_amount" || f.Currency == nil || f.Currency.Name != "price_currency" {
		t.Errorf("price: got %+v", f)
	}
	if f := byName["category"]; f.Column.Name != "category_id" || f.Relation == nil || f.Related != built[1] {
		t.Errorf("category: got %+v", f)
	}
	if f := byName["status"]; !slices.Equal(f.Options, []any{testapp.Draft, testapp.Live, testapp.OutOfStock}) {
		t.Errorf("status: got %v", f.Options)
	}
	if when := byName["weight"].VisibleWhen; when == nil || !slices.Equal(when.Of[0].Texts, []string{"live"}) || !slices.Equal(when.Of[1].Texts, []string{"5"}) {
		t.Errorf("weight: got %+v", when)
	}
	if root := s.Form.Root; root.Kind != "stack" || root.Children[0].Children[0].Field.Label != "Name" || s.Singular != "Product" {
		t.Errorf("got %+v, singular %q", s.Form.Root, s.Singular)
	}
}

func TestAConditionTakesAValueOfTheFieldItReads(t *testing.T) {
	t.Parallel()

	build(t, inForm(
		field.Text("name").VisibleWhen(cond.And(
			cond.Eq("status", testapp.Live), cond.In("status", "draft", "live"),
			cond.Gt("stock", 5), cond.Eq("active", true),
			cond.Gt("price", 100), cond.Lte("price", 9.5), cond.Lt("price", numeric.MustParse("20.00")),
			cond.Gt("weight", 1), cond.Gte("released_on", "2026-01-31"), cond.Ne("category", 3),
			cond.Empty("description"),
		)),
		field.Select("status"), field.Number("stock"), field.Toggle("active"), field.Money("price"),
		field.Decimal("weight"), field.Date("released_on"), field.BelongsTo("category"), field.Textarea("description"),
	), resource.Of[testapp.Category]())
}

type named struct {
	resource.Base[testapp.Category]
}

func (named) Meta() resource.Meta { return resource.Meta{Singular: "Shelf", NoDrafts: true} }

func TestASingularAndDraftsCanBeSaid(t *testing.T) {
	t.Parallel()

	s := build(t, named{})[0]

	if s.Singular != "Shelf" || !s.NoDrafts {
		t.Errorf("got %q, %v", s.Singular, s.NoDrafts)
	}
}

type centsInTable struct{ products }

func (centsInTable) Table() []column.Column { return []column.Column{column.Money("price").Cents()} }

type stockInYen struct{ products }

func (stockInYen) Table() []column.Column {
	return []column.Column{column.Money("stock").Currency("JPY")}
}

func TestTableAndFormAgreeOnAnAmountsCurrency(t *testing.T) {
	t.Parallel()

	refused(t, stockInYen{inForm(field.Money("stock").Currency("EUR"))},
		`Form: "stock" is in JPY in Table and in EUR in Form. Give both the same Currency.`)
	refused(t, stockInYen{inForm(field.Number("stock"))},
		`Form: field.Number("stock") would read and write minor units, but Table shows "stock" as money. Use field.Money("stock").Currency("JPY").`)
	build(t, stockInYen{inForm(field.Money("stock").Currency("JPY"))})
}

func TestTableAndFormAgreeOnAnAmountsUnit(t *testing.T) {
	t.Parallel()

	want := `Form: "price" is Cents in one of Table and Form, but not in both. Add Cents to both, or remove it.`
	refused(t, centsInTable{inForm(field.Money("price"))}, want)
	build(t, centsInTable{inForm(field.Money("price").Cents())})
}

type filled struct {
	model.Model
	ID    int64
	Name  string
	Stock int64
}

func (f *filled) Creating(context.Context) error { return nil }

type filledForm struct{ resource.Base[filled] }

func (filledForm) Form() layout.Node { return field.Text("name") }

type keyed struct {
	model.Model
	ID   string
	Name string
}

type keyedForm struct{ resource.Base[keyed] }

func (keyedForm) Form() layout.Node { return field.Text("name") }

type accounts struct{ resource.Base[testapp.User] }

func (accounts) Form() layout.Node {
	return layout.Stack(field.Text("name"), field.Email("email"), field.Toggle("is_admin"))
}

func TestCreatingIsOffWhenARequiredColumnIsMissing(t *testing.T) {
	t.Parallel()

	short := inForm(field.Text("name"), field.Select("status"), field.Money("price").Currency("EUR"), field.Toggle("active"))
	whole := inForm(field.Text("name"), field.Select("status"), field.Money("price").Currency("EUR"), field.Toggle("active"), field.Number("stock"))

	for name, tt := range map[string]struct {
		resource resource.Resource
		off      string
	}{
		"a number is missing":  {short, "stock"},
		"everything is there":  {whole, ""},
		"a hook fills it":      {filledForm{}, ""},
		"a key nobody makes":   {keyedForm{}, `key "id"`},
		"a secret is required": {accounts{}, "password"},
	} {
		s := build(t, tt.resource)[0]
		var denial *auth.Denial
		refusedCreate := errors.As(s.MayCreate(context.Background()), &denial)
		if (tt.off == "") != (s.CreateOff == "") || !strings.Contains(s.CreateOff, tt.off) || refusedCreate != (tt.off != "") {
			t.Errorf("%s: got %q", name, s.CreateOff)
		}
	}
}

type owner struct {
	model.Model
	ID   string `db:",ulid"`
	Name string
}

type pet struct {
	model.Model
	ID      int64
	Name    string
	OwnerID string
	Owner   *owner `model:"belongs_to"`
}

type petForm struct{ resource.Base[pet] }

func (petForm) Form() layout.Node { return field.Text("name") }

type petFormWithOwner struct{ resource.Base[pet] }

func (petFormWithOwner) Form() layout.Node {
	return layout.Stack(field.Text("name"), field.BelongsTo("owner"))
}

func TestATextKeyOfAnotherRecordIsNotLeftEmpty(t *testing.T) {
	t.Parallel()

	without := build(t, petForm{}, resource.Of[owner]())[0]
	with := build(t, petFormWithOwner{}, resource.Of[owner]())[0]

	if !strings.HasPrefix(without.CreateOff, "owner_id: ") || with.CreateOff != "" {
		t.Errorf("got %q and %q", without.CreateOff, with.CreateOff)
	}
}

type viewOnly struct{ products }

func (viewOnly) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{AllRecords: true}
}

func TestOnlyAResourceThatMayCreateWarnsThatItCant(t *testing.T) {
	t.Parallel()

	short := inForm(field.Text("name"))
	var found problems.List
	quiet := screens.Build([]resource.Resource{viewOnly{short}}, screens.Options{UserType: reflect.TypeFor[testapp.User]()}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	if got := quiet[0].CreateWarning(); got != "" {
		t.Errorf("without Create: got %q", got)
	}
	if got := build(t, short)[0].CreateWarning(); !strings.Contains(got, "stock") {
		t.Errorf("with AllowAll: got %q", got)
	}
}

func TestAllowAllAllowsEveryOperation(t *testing.T) {
	t.Parallel()

	open := build(t, resource.Of[testapp.Tag]())[0]
	var found problems.List
	closed := screens.Build([]resource.Resource{resource.Of[testapp.Tag]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User]()}, &found)[0]
	record := &testapp.Tag{}
	ctx := context.Background()

	for name, ask := range map[string]func(*screens.Screen) error{
		"view":   func(s *screens.Screen) error { return s.MayView(ctx, record) },
		"create": func(s *screens.Screen) error { return s.MayCreate(ctx) },
		"update": func(s *screens.Screen) error { return s.MayUpdate(ctx, record) },
		"delete": func(s *screens.Screen) error { return s.MayDelete(ctx, record) },
	} {
		if err := ask(open); err != nil {
			t.Errorf("%s with AllowAll: %v", name, err)
		}
		var denial *auth.Denial
		if err := ask(closed); !errors.As(err, &denial) {
			t.Errorf("%s without it: got %v", name, err)
		}
	}
}
