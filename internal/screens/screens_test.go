package screens_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func build(t testing.TB, resources ...resource.Resource) []*screens.Screen {
	t.Helper()

	var found problems.List
	built := screens.Build(resources, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return built
}

func shape(s *screens.Screen) []string {
	var columns []string
	for _, c := range s.Columns {
		columns = append(columns, c.Name+"("+string(c.Kind)+")")
	}

	return columns
}

func TestAScreenFromTheModelAlone(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[testapp.Product]())[0]

	if s.Slug != "products" || s.Label != "Products" || s.Icon != "package" || s.Sort != "-created_at" || s.Group != "" || s.Count || s.Total != resource.ExactTotal {
		t.Errorf("got %+v", s)
	}
	want := []string{"name(text)", "category.name(text)", "status(badge)", "price(money)", "weight(decimal)", "stock(number)", "created_at(datetime)"}
	if got := shape(s); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	var searchable, sortable, labels []string
	for _, c := range s.Columns {
		if c.Searchable {
			searchable = append(searchable, c.Name)
		}
		if c.Sortable {
			sortable = append(sortable, c.Name)
		}
		labels = append(labels, c.Label)
	}
	if !slices.Equal(searchable, []string{"name"}) {
		t.Errorf("searchable: %v", searchable)
	}
	if !slices.Equal(sortable, []string{"name", "status", "price", "weight", "stock", "created_at"}) {
		t.Errorf("sortable: %v", sortable)
	}
	if !slices.Equal(labels, []string{"Name", "Category", "Status", "Price", "Weight", "Stock", "Created at"}) {
		t.Errorf("labels: %v", labels)
	}

	category, price, created := s.Columns[1], s.Columns[3], s.Columns[6]
	if category.Relation == nil || category.Relation.ForeignKey != "category_id" || category.Field.Name != "name" || category.Related != nil {
		t.Errorf("got category %+v", category)
	}
	if price.Field.Name != "price_amount" || price.Currency == nil || price.Currency.Name != "price_currency" {
		t.Errorf("got price %+v", price)
	}
	if !created.Since {
		t.Error("created_at doesn't say how long ago")
	}
}

func TestARelatedColumnKnowsItsResource(t *testing.T) {
	t.Parallel()

	built := build(t, resource.Of[testapp.Product](), resource.Of[testapp.Category]())

	if built[0].Columns[1].Related != built[1] {
		t.Error("the related screen isn't the categories resource")
	}
	if got := shape(built[1]); !slices.Equal(got, []string{"name(text)"}) || built[1].Sort != "-id" {
		t.Errorf("got %v sorted by %q: a foreign key isn't a column", got, built[1].Sort)
	}
}

func TestDerivedScreensNeverNameASecretColumn(t *testing.T) {
	t.Parallel()

	for _, s := range build(t, resource.Of[testapp.User](), resource.Of[testapp.Product]()) {
		for _, c := range s.Columns {
			for _, secret := range []string{"password", "remember_token", "api_token", "cost_note"} {
				if strings.Contains(c.Name, secret) || c.Field.Name == secret {
					t.Errorf("%s shows %s", s.Slug, c.Name)
				}
			}
		}
	}
	if got := shape(build(t, resource.Of[testapp.User]())[0]); !slices.Equal(got, []string{"name(text)", "email(text)", "is_admin(boolean)"}) {
		t.Errorf("got users %v", got)
	}
}

func TestExceptAndOnly(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		resource resource.Resource
		want     []string
	}{
		"except": {
			resource.Of[testapp.Product]().Except("price", "category"),
			[]string{"name(text)", "status(badge)", "weight(decimal)", "stock(number)", "created_at(datetime)"},
		},
		"only, in its order": {
			resource.Of[testapp.Product]().Only("stock", "name"),
			[]string{"stock(number)", "name(text)"},
		},
		"only reaches past the first five, and into long text": {
			resource.Of[testapp.Product]().Only("name", "active", "released_on", "description", "category"),
			[]string{"name(text)", "active(boolean)", "released_on(date)", "description(text)", "category.name(text)"},
		},
		"only and except": {
			resource.Of[testapp.Product]().Only("name", "stock").Except("stock"),
			[]string{"name(text)"},
		},
	} {
		if got := shape(build(t, tt.resource)[0]); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestTrimmingNeverChangesTheOriginal(t *testing.T) {
	t.Parallel()

	base := resource.Of[testapp.Product]().Except("price")
	_ = base.Except("stock")
	_ = base.Only("name")

	if got := len(build(t, base)[0].Columns); got != 6 {
		t.Errorf("got %d columns", got)
	}
}

type grouped struct{ resource.Base[testapp.Product] }

func (grouped) Meta() resource.Meta {
	return resource.Meta{Group: "Shop", DefaultSort: "-price", Count: true, Total: resource.NoTotal}
}

type labelled struct{ resource.Base[testapp.Product] }

func (labelled) Meta() resource.Meta { return resource.Meta{Icon: "store"} }

func TestAWrittenIconIsKept(t *testing.T) {
	t.Parallel()

	if got := build(t, labelled{})[0].Icon; got != "store" {
		t.Errorf("got %q", got)
	}
}

func TestAPartlyWrittenMeta(t *testing.T) {
	t.Parallel()

	s := build(t, grouped{})[0]

	if s.Slug != "products" || s.Label != "Products" || s.Icon != "package" || s.Group != "Shop" || s.Sort != "-price" || !s.Count || s.Total != resource.NoTotal {
		t.Errorf("got %+v", s)
	}
}

type document struct {
	ID      string `db:",uuid"`
	Ref     uuid.UUID
	Payload db.JSON[map[string]string]
}

// PostgreSQL can't search a uuid column or order a JSON one.
func TestADerivedScreenAsksNothingTheDatabaseRefuses(t *testing.T) {
	t.Parallel()

	derived := build(t, resource.Of[document]())[0]
	if got := shape(derived); !slices.Equal(got, []string{"id(text)"}) || derived.Columns[0].Searchable {
		t.Errorf("got %v, searchable %v", got, derived.Columns[0].Searchable)
	}

	only := build(t, resource.Of[document]().Only("ref"))[0]
	if got := shape(only); !slices.Equal(got, []string{"ref(text)"}) || !only.Columns[0].Sortable {
		t.Errorf("got %v, sortable %v", got, only.Columns[0].Sortable)
	}
}

type documents struct{ resource.Base[document] }

func (documents) Table() []column.Column {
	return []column.Column{
		column.Text("id").Searchable(),
		column.Text("payload").Display(func(context.Context, any) string { return "" }).Sortable(),
	}
}

func TestSortingAndSearchingWhatTheDatabaseCantIsRefused(t *testing.T) {
	t.Parallel()

	var found problems.List
	screens.Build([]resource.Resource{documents{}}, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)

	err := found.Err()
	for _, want := range []string{
		`Table: column.Text("id") is Searchable, but a uuid column can't be searched. Remove Searchable.`,
		`Table: column.Text("payload") is Sortable, but its column can't be ordered. Remove Sortable.`,
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestOnlyARelatedColumnKeepsItsKind(t *testing.T) {
	t.Parallel()

	got := shape(build(t, resource.Of[testapp.Product]().Only("category.team_id"))[0])

	if !slices.Equal(got, []string{"category.team_id(number)"}) {
		t.Errorf("got %v", got)
	}
}
