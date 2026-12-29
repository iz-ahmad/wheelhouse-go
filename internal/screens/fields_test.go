package screens_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// spelled is a condition as "name(kind) Label: operators".
func spelled(conditions []screens.Condition) []string {
	var out []string
	for _, c := range conditions {
		out = append(out, c.Name+"("+string(c.Kind)+") "+c.Label+": "+strings.Join(c.Operators(), " "))
	}

	return out
}

func offeredAs(conditions []screens.Condition) []string {
	var out []string
	for _, c := range conditions {
		out = append(out, c.Name+"("+string(c.Kind)+")")
	}

	return out
}

type listing struct {
	resource.Base[testapp.Product]
	columns []column.Column
	filters []filter.Filter
}

func (s listing) Table() []column.Column   { return s.columns }
func (s listing) Filters() []filter.Filter { return s.filters }

type unfiltered struct{ resource.Base[testapp.Product] }

func (unfiltered) Meta() resource.Meta { return resource.Meta{NoAdvancedFilter: true} }

// closed is a resource nobody may open.
type closed[T any] struct{ resource.Base[T] }

func (closed[T]) Policy() policy.Policy {
	return policy.For[testapp.User, T]{
		AllRecords: true,
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Deny("no") }
		},
	}
}

// Keeper keeps its posts out of its own JSON, and joins on a secret.
type Keeper struct {
	model.Model
	ID    int64
	Name  string
	Posts []testapp.Post `model:"has_many,foreign_key=author_id" json:"-"`
	Held  []Held         `model:"has_many,foreign_key=pin"`
}

type Held struct {
	model.Model
	ID  int64
	Pin int64
}

func TestFieldsComeFromFiltersAndColumns(t *testing.T) {
	t.Parallel()

	got := spelled(build(t, resource.Of[testapp.Product](), resource.Of[testapp.Category]())[0].Conditions)
	want := []string{
		"category(belongs_to) Category: any_of none_of empty filled",
		"status(select) Status: any_of none_of",
		"created_at(date_range) Created at: between outside",
		"name(text) Name: contains lacks starts ends is is_not empty filled",
		"weight(number_range) Weight: between outside empty filled",
		"stock(number_range) Stock: between outside",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	related := spelled(build(t, resource.Of[testapp.User](), resource.Of[testapp.Post](), resource.Of[testapp.Profile]())[0].Conditions)
	want = []string{
		"is_admin(boolean) Is admin: is",
		"name(text) Name: contains lacks starts ends is is_not empty filled",
		"email(text) Email: contains lacks starts ends is is_not empty filled",
		"posts(related) Posts: count",
		"profile(related) Profile: count",
	}
	if !slices.Equal(related, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(related, "\n"), strings.Join(want, "\n"))
	}
}

// A money column is offered with one currency, and a filter's own label,
// options and currency win over the column's.
func TestFieldsTakeTheirFiltersWord(t *testing.T) {
	t.Parallel()

	built := build(t, listing{
		columns: []column.Column{column.Text("name"), column.Money("price"), column.Badge("status")},
		filters: []filter.Filter{filter.NumberRange("price").Currency("EUR").Label("Cost")},
	})[0]
	if got := offeredAs(built.Conditions); !slices.Equal(got, []string{"price(number_range)", "name(text)", "status(select)"}) {
		t.Fatalf("got %v", got)
	}
	if price := built.Conditions[0]; price.Label != "Cost" || price.Filter.Filter.Currency != "EUR" || price.Currency == nil {
		t.Errorf("got %+v", price)
	}
	if status := built.Conditions[2]; len(status.Choices()) != 3 || status.Choices()[0].Value != "draft" {
		t.Errorf("got %+v", status.Choices())
	}

	whole := build(t, tabled[testapp.Order]{columns: []column.Column{column.Money("total").Currency("EUR")}})[0]
	if got := offeredAs(whole.Conditions); !slices.Equal(got, []string{"total(number_range)"}) || whole.Conditions[0].Filter.Filter.Currency != "EUR" {
		t.Errorf("got %v", got)
	}
}

func TestFieldsLeaveOutWhatIsHidden(t *testing.T) {
	t.Parallel()

	masked := func(context.Context, any) string { return "***" }
	columns := []column.Column{
		column.Text("name").Display(masked), column.Text("description"), column.Money("price"),
		column.Badge("status").Display(masked), column.DateTime("created_at").HiddenByDefault(),
	}
	// Money in several currencies can't be compared, and a masked value could be
	// found out one character at a time.
	got := offeredAs(build(t, listing{columns: columns, filters: []filter.Filter{}})[0].Conditions)
	if !slices.Equal(got, []string{"description(text)", "created_at(date_range)"}) {
		t.Errorf("got %v", got)
	}
	got = offeredAs(build(t, listing{columns: columns, filters: []filter.Filter{filter.Select("status")}})[0].Conditions)
	if !slices.Equal(got, []string{"status(select)", "description(text)", "created_at(date_range)"}) {
		t.Errorf("with a filter: got %v", got)
	}

	// A filter the panel derived from a column is not one the application named.
	derived := tabled[testapp.Product]{columns: []column.Column{
		column.Text("name"), column.Date("released_on").Display(masked), column.Text("category.name").Display(masked),
	}}
	if got := offeredAs(build(t, derived, resource.Of[testapp.Category]())[0].Conditions); !slices.Equal(got, []string{"name(text)"}) {
		t.Errorf("derived filters: got %v", got)
	}

	for _, secret := range []struct {
		built []*screens.Screen
		name  string
	}{
		{build(t, resource.Of[testapp.Product]()), "api_token"},
		{build(t, resource.Of[testapp.User]()), "password"},
	} {
		if slices.ContainsFunc(secret.built[0].Conditions, func(c screens.Condition) bool { return c.Name == secret.name }) {
			t.Errorf("%s is offered", secret.name)
		}
	}

	// No resource decides who may count what points at a user.
	if got := offeredAs(build(t, resource.Of[testapp.User]())[0].Conditions); !slices.Equal(got, []string{"is_admin(boolean)", "name(text)", "email(text)"}) {
		t.Errorf("got %v", got)
	}
	// A relationship the model keeps out of its JSON, and one that joins on a
	// secret.
	kept := build(t, resource.Of[Keeper](), resource.Of[testapp.Post](), resource.Of[Held](), resource.Of[testapp.User]())[0]
	if got := offeredAs(kept.Conditions); !slices.Equal(got, []string{"name(text)"}) {
		t.Errorf("got %v", got)
	}
}

func TestRelatedFieldsFollowTheirPolicy(t *testing.T) {
	t.Parallel()

	built := build(t, resource.Of[testapp.Product](), closed[testapp.Category]{})[0]
	ctx := auth.WithUser(context.Background(), &testapp.User{ID: 1})
	offered, err := built.OfferedConditions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := offeredAs(offered); slices.Contains(got, "category(belongs_to)") || !slices.Contains(got, "status(select)") {
		t.Errorf("got %v", got)
	}

	users := build(t, resource.Of[testapp.User](), closed[testapp.Post]{}, resource.Of[testapp.Profile]())[0]
	offered, err = users.OfferedConditions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := offeredAs(offered); slices.Contains(got, "posts(related)") || !slices.Contains(got, "profile(related)") {
		t.Errorf("got %v", got)
	}
}

func TestNoAdvancedFilter(t *testing.T) {
	t.Parallel()

	if got := build(t, unfiltered{})[0].Conditions; len(got) != 0 {
		t.Errorf("got %v", offeredAs(got))
	}
}

// Stamped keeps a reference the database types as uuid, which can't be searched
// as text.
type Stamped struct {
	model.Model
	ID   int64
	Name string
	Ref  string `db:",uuid"`
}

func TestAUUIDColumnIsNotText(t *testing.T) {
	t.Parallel()

	built := build(t, tabled[Stamped]{columns: []column.Column{column.Text("name"), column.Text("ref")}})[0]
	if got := offeredAs(built.Conditions); !slices.Equal(got, []string{"name(text)"}) {
		t.Errorf("got %v", got)
	}
}

func TestEmptyIsOfferedWhereItCanBe(t *testing.T) {
	t.Parallel()

	built := build(t, tabled[testapp.Meeting]{columns: []column.Column{
		column.Text("name"), column.Text("note"), column.DateTime("starts_at"), column.Number("ratio"),
		column.Number("seats"), column.Boolean("online"), column.Number("deposit"), column.Text("alias"),
	}})[0]
	empty := map[string]bool{}
	for _, c := range built.Conditions {
		empty[c.Name] = slices.Contains(c.Operators(), "empty") && slices.Contains(c.Operators(), "filled")
	}
	for name, want := range map[string]bool{
		"name": true, "note": true, "starts_at": true, "ratio": true, "seats": false, "online": true,
		"deposit": true, "alias": true,
	} {
		if empty[name] != want {
			t.Errorf("%s: got %v, want %v in %v", name, empty[name], want, spelled(built.Conditions))
		}
	}
}
