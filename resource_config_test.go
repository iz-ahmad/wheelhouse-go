package wheelhouse_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type posts struct{ resource.Base[testapp.Post] }

func (posts) Meta() resource.Meta { return resource.Meta{Slug: "posts", Label: "Posts"} }

type drafts struct{ resource.Base[testapp.Post] }

func (drafts) Meta() resource.Meta { return resource.Meta{Slug: "posts", Label: "Drafts"} }

type spaced struct{ resource.Base[testapp.Post] }

func (spaced) Meta() resource.Meta { return resource.Meta{Slug: "My Posts", Label: "My posts"} }

type note struct{ Text string }

type notes struct{ resource.Base[note] }

// withResources opens the resources to everyone, so that each test says only
// what it is about.
func withResources(resources ...resource.Resource) *wheelhouse.Panel[testapp.User] {
	return wheelhouse.New(func(cfg *settings) {
		cfg.AllowAll = true
		cfg.Resources = append(cfg.Resources, resources...)
	})
}

func expectProblems(t *testing.T, panel *wheelhouse.Panel[testapp.User], wants ...string) {
	t.Helper()

	err := start(nil, panel)
	if err == nil {
		t.Fatal("the application started")
	}
	count := "wheelhouse: 1 problem stops the panel from starting:"
	if len(wants) > 1 {
		count = "wheelhouse: " + strconv.Itoa(len(wants)) + " problems stop the panel from starting:"
	}
	if !strings.Contains(err.Error(), count) {
		t.Errorf("want %q:\n%v", count, err)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), "  - "+want) {
			t.Errorf("the error doesn't say %q:\n%v", want, err)
		}
	}
}

func TestBrokenResourcesAreAllReported(t *testing.T) {
	t.Parallel()

	var missing *drafts
	expectProblems(t, withResources(posts{}, drafts{}, spaced{}, notes{}, nil, missing),
		`Config.Resources[1] (wheelhouse_test.drafts): the slug "posts" is already used by wheelhouse_test.posts. Give each resource a slug of its own.`,
		`Config.Resources[2] (wheelhouse_test.spaced): the slug "My Posts" can't be used in a URL. Use lowercase letters, digits and single dashes, such as blog-posts.`,
		"Config.Resources[3] (wheelhouse_test.notes): a model's key is its ID field, but wheelhouse_test.note has no ID field.",
		"Config.Resources[4]: the resource is nil. Remove it, or set it to a resource.",
		"Config.Resources[5]: the resource is nil. Remove it, or set it to a resource.",
	)
}

type table []column.Column

type unknownColumn struct{ resource.Base[testapp.Post] }

func (unknownColumn) Meta() resource.Meta { return resource.Meta{Slug: "a"} }
func (unknownColumn) Table() []column.Column {
	return table{column.Text("titel"), column.Text("zzzzzz"), column.Text("authr.name"), column.Text("author.nam")}
}

type unknownNames struct{ resource.Base[testapp.Post] }

func (unknownNames) Meta() resource.Meta {
	return resource.Meta{Slug: "b", Icon: "buildng", DefaultSort: "-titel"}
}

type secretColumn struct{ resource.Base[testapp.User] }

func (secretColumn) Meta() resource.Meta    { return resource.Meta{Slug: "c", DefaultSort: "password"} }
func (secretColumn) Table() []column.Column { return table{column.Text("password")} }

type wrongKind struct{ resource.Base[testapp.Product] }

func (wrongKind) Meta() resource.Meta { return resource.Meta{Slug: "d"} }
func (wrongKind) Table() []column.Column {
	return table{
		column.Boolean("name"),
		column.Number("description"),
		column.Text("price"),
		column.Money("stock"),
		column.Number("price_amount").Searchable(),
		column.Text("status").Since(),
		column.Date("released_on").Tones(map[any]column.Tone{}),
		column.Text("weight").Currency("EUR"),
	}
}

type related struct{ resource.Base[testapp.Post] }

func (related) Meta() resource.Meta { return resource.Meta{Slug: "e"} }
func (related) Table() []column.Column {
	return table{
		column.Text("author.name").Sortable(),
		column.Text("author.email").Searchable(),
		column.Number("tags.id"),
		column.Text("author.profile.bio"),
		column.Text("title"),
		column.Text("title"),
	}
}

type empty struct{ resource.Base[testapp.Tag] }

func (empty) Meta() resource.Meta    { return resource.Meta{Slug: "f"} }
func (empty) Table() []column.Column { return nil }

type wrongSignature struct{ resource.Base[testapp.Tag] }

func (wrongSignature) Meta() string    { return "tags" }
func (wrongSignature) Table() []string { return nil }
func (wrongSignature) Policy()         {}

type pointerTable struct{ resource.Base[testapp.Comment] }

func (*pointerTable) Table() []column.Column { return nil }

type ownSlug struct{ resource.Base[testapp.Profile] }

func (ownSlug) Meta() resource.Meta { return resource.Meta{Slug: "assets"} }

func TestEveryMistakeInAResourceSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	expectProblems(t, withResources(
		unknownColumn{}, unknownNames{}, secretColumn{}, wrongKind{}, related{}, empty{},
		wrongSignature{}, pointerTable{}, ownSlug{},
		resource.Of[testapp.Category]().Except("nam"),
		resource.Of[testapp.Product]().Only("api_token", "stok"),
	),
		`Config.Resources[0] (wheelhouse_test.unknownColumn): Table: no column "titel" on testapp.Post, did you mean "title"?`,
		`Config.Resources[0] (wheelhouse_test.unknownColumn): Table: no column "zzzzzz" on testapp.Post. Its columns are id, team_id, author_id, title, body, price_amount, price_currency.`,
		`Config.Resources[0] (wheelhouse_test.unknownColumn): Table: no relationship "authr" on testapp.Post, did you mean "author"?`,
		`Config.Resources[0] (wheelhouse_test.unknownColumn): Table: no column "nam" on testapp.User, did you mean "name"?`,
		`Config.Resources[1] (wheelhouse_test.unknownNames): Icon: no icon "buildng", did you mean "building"?`,
		`Config.Resources[1] (wheelhouse_test.unknownNames): DefaultSort: no column "titel" on testapp.Post, did you mean "title"?`,
		`Config.Resources[2] (wheelhouse_test.secretColumn): DefaultSort: "password" holds a secret, so the panel never shows it. Remove it.`,
		`Config.Resources[2] (wheelhouse_test.secretColumn): Table: "password" holds a secret, so the panel never shows it. Remove it.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Boolean("name") needs a bool, but Name is a string. Use column.Text.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Number("description") needs an integer or a float, but Description is a *string. Use column.Text.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Text("price") needs a string, but Price is a money struct. Use column.Money.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Money("stock") needs a currency. Add Currency, such as Currency("EUR").`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Number("price_amount") is Searchable, but only text can be searched. Remove Searchable.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Text("status") has Since, which is for dates. Remove it.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Date("released_on") has Tones or Labels, which are for badges. Remove them.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Text("weight") needs a string, but Weight is a *numeric.Decimal. Use column.Decimal.`,
		`Config.Resources[3] (wheelhouse_test.wrongKind): Table: column.Text("weight") has Currency, which is for Money and Decimal. Remove it.`,
		`Config.Resources[4] (wheelhouse_test.related): Table: column.Text("author.name") can't be sorted by a related column yet. Remove Sortable.`,
		`Config.Resources[4] (wheelhouse_test.related): Table: column.Text("author.email") can't be searched by a related column yet. Remove Searchable.`,
		`Config.Resources[4] (wheelhouse_test.related): Table: column.Number("tags.id") shows several records, which only column.Text can. Use column.Text.`,
		`Config.Resources[4] (wheelhouse_test.related): Table: "author.profile.bio" goes through more than one relationship. Name one, such as "author.name".`,
		`Config.Resources[4] (wheelhouse_test.related): Table: "title" is listed twice. Remove one.`,
		`Config.Resources[5] (wheelhouse_test.empty): Table: it returns no columns. Add one, or remove the method.`,
		`Config.Resources[6] (wheelhouse_test.wrongSignature): Meta has the wrong signature, so it is never called. Write: func (wrongSignature) Meta() resource.Meta`,
		`Config.Resources[6] (wheelhouse_test.wrongSignature): Table has the wrong signature, so it is never called. Write: func (wrongSignature) Table() []column.Column`,
		`Config.Resources[6] (wheelhouse_test.wrongSignature): Policy has the wrong signature, so it is never called. Write: func (wrongSignature) Policy() policy.Policy`,
		`Config.Resources[7] (wheelhouse_test.pointerTable): Table is on *pointerTable, but the resource is a pointerTable. Change its receiver to (pointerTable).`,
		`Config.Resources[8] (wheelhouse_test.ownSlug): the slug "assets" is the panel's own. Set another in Meta.`,
		`Config.Resources[9] (resource.Of[testapp.Category]): Except: no column "nam" on testapp.Category, did you mean "name"?`,
		`Config.Resources[10] (resource.Of[testapp.Product]): Only: "api_token" holds a secret, so the panel never shows it. Remove it.`,
		`Config.Resources[10] (resource.Of[testapp.Product]): Only: no column "stok" on testapp.Product, did you mean "stock"?`,
	)
}

type unpoliced struct{ resource.Base[testapp.Tag] }

type scopeless struct{ resource.Base[testapp.Post] }

func (scopeless) Policy() policy.Policy { return policy.For[testapp.User, testapp.Post]{} }

type otherModel struct{ resource.Base[testapp.Comment] }

func (otherModel) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{AllRecords: true}
}

type staff struct{ testapp.User }

type otherUser struct{ resource.Base[testapp.Profile] }

func (otherUser) Policy() policy.Policy {
	return policy.For[staff, testapp.Profile]{AllRecords: true}
}

type nilPolicy struct{ resource.Base[testapp.User] }

func (nilPolicy) Policy() policy.Policy { return nil }

func TestAResourceNeedsAPolicy(t *testing.T) {
	t.Parallel()

	panel := wheelhouse.New(func(cfg *settings) {
		cfg.Resources = []resource.Resource{unpoliced{}, scopeless{}, otherModel{}, otherUser{}, nilPolicy{}}
	})

	expectProblems(t, panel,
		`Config.Resources[0] (wheelhouse_test.unpoliced): it has no policy, so nobody could use it. Add Policy, or set Config.AllowAll to let everyone who may open the panel use it.`,
		`Config.Resources[1] (wheelhouse_test.scopeless): Policy: Scope is missing: say which records are visible, or set AllRecords.`,
		`Config.Resources[2] (wheelhouse_test.otherModel): Policy is for testapp.Tag, but the resource's model is testapp.Comment. Use policy.For[testapp.User, testapp.Comment].`,
		`Config.Resources[3] (wheelhouse_test.otherUser): Policy is for the user type wheelhouse_test.staff, but the panel signs in testapp.User. Use policy.For[testapp.User, testapp.Profile].`,
		`Config.Resources[4] (wheelhouse_test.nilPolicy): Policy returns nil. Return a policy, or remove the method.`,
	)
}

type openTags struct{ resource.Base[testapp.Tag] }

func (openTags) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{
		ViewAny:    func() auth.Ability[testapp.User] { return func(context.Context, *testapp.User) error { return nil } },
		AllRecords: true,
	}
}

func TestAResourceWithAPolicyNeedsNoAllowAll(t *testing.T) {
	t.Parallel()

	panel := wheelhouse.New(func(cfg *settings) { cfg.Resources = []resource.Resource{openTags{}} })

	if err := start(nil, panel); err != nil {
		t.Fatal(err)
	}
}

func TestAValidResourceStarts(t *testing.T) {
	t.Parallel()

	if err := start(nil, withResources(posts{}, resource.Of[testapp.Tag]())); err != nil {
		t.Fatal(err)
	}
}
