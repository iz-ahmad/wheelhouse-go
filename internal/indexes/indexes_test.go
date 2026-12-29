package indexes_test

import (
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/indexes"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestMissing(t *testing.T) {
	t.Parallel()

	sorted := []indexes.Need{{Column: "created_at", Why: "sorting"}}
	both := []indexes.Need{{Column: "stock", Why: "sorting"}, {Column: "stock", Why: "filtering"}}
	lacking := []indexes.Advice{{Table: "products", Column: "created_at", Why: "sorting", Line: `t.Index("created_at")`}}
	index := func(columns ...string) []string { return columns }

	for what, c := range map[string]struct {
		needs []indexes.Need
		have  [][]string
		want  []indexes.Advice
	}{
		"served first":                  {sorted, [][]string{index("created_at", "id")}, nil},
		"named in another case":         {sorted, [][]string{index("Created_At")}, nil},
		"behind deleted_at":             {sorted, [][]string{index("deleted_at", "created_at")}, nil},
		"behind something else":         {sorted, [][]string{index("status", "created_at")}, lacking},
		"third behind deleted_at":       {sorted, [][]string{index("deleted_at", "status", "created_at")}, lacking},
		"by the key":                    {[]indexes.Need{{Column: "id", Why: "sorting"}}, [][]string{index("id")}, nil},
		"by a unique index":             {sorted, [][]string{index("created_at")}, nil},
		"by an expression only":         {sorted, [][]string{index()}, lacking},
		"two needs on one column, once": {both, nil, []indexes.Advice{{Table: "products", Column: "stock", Why: "sorting", Line: `t.Index("stock")`}}},
	} {
		if got := indexes.Missing("products", c.needs, c.have); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", what, got, c.want)
		}
	}
}

type indexedProducts struct{ resource.Base[testapp.Product] }

func (indexedProducts) Meta() resource.Meta { return resource.Meta{DefaultSort: "-created_at"} }

func (indexedProducts) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(), column.Money("price").Sortable(),
		column.Text("category.name"), column.Number("stock"), column.DateTime("created_at").Sortable(),
	}
}

func (indexedProducts) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status"), filter.Boolean("active"), filter.BelongsTo("category"),
		filter.DateRange("released_on"), filter.NumberRange("stock"),
	}
}

func needs(t *testing.T, r resource.Resource) []indexes.Need {
	t.Helper()

	var found problems.List
	built := screens.Build([]resource.Resource{r, resource.Of[testapp.Category]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return indexes.Needs(built[0])
}

// Selects and yes/no filters have too few values for an index to help, and a
// search matches inside the text.
func TestNeeds(t *testing.T) {
	t.Parallel()

	want := []indexes.Need{
		{Column: "created_at", Why: "sorting"}, {Column: "name", Why: "sorting"}, {Column: "price_amount", Why: "sorting"},
		{Column: "category_id", Why: "filtering"}, {Column: "released_on", Why: "filtering"}, {Column: "stock", Why: "filtering"},
	}
	if got := needs(t, indexedProducts{}); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	trashed := needs(t, resource.Of[testapp.Note]())
	if !slices.Contains(trashed, indexes.Need{Column: "deleted_at", Why: "the trash"}) {
		t.Errorf("a list with a trash: %+v", trashed)
	}
	if slices.ContainsFunc(trashed, func(n indexes.Need) bool { return n.Column == "id" }) {
		t.Errorf("the key always has an index: %+v", trashed)
	}
}

// A table is large past 10,000 rows, and no more of it is read than that.
func TestLarge(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	rows := func(n int) []db.Values {
		out := make([]db.Values, n)
		for i := range out {
			out[i] = db.Values{"name": "n"}
		}

		return out
	}
	for range 10 {
		if err := db.Table("tags").Insert(ctx, rows(1000)...); err != nil {
			t.Fatal(err)
		}
	}
	if large, err := indexes.Large(ctx, "tags"); err != nil || large {
		t.Fatalf("10,000 rows: %v, %v", large, err)
	}
	if err := db.Table("tags").Insert(ctx, rows(1)...); err != nil {
		t.Fatal(err)
	}
	if large, err := indexes.Large(ctx, "tags"); err != nil || !large {
		t.Fatalf("10,001 rows: %v, %v", large, err)
	}
}

// Only what a request sorted and filtered by is looked at.
func TestAsked(t *testing.T) {
	t.Parallel()

	var found problems.List
	built := screens.Build([]resource.Resource{indexedProducts{}, resource.Of[testapp.Category]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	want := []indexes.Need{{Column: "price_amount", Why: "sorting"}, {Column: "category_id", Why: "filtering"}}
	if got := indexes.Asked(built[0], "-price", []string{"status", "category"}, false); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := indexes.Asked(built[0], "-id", nil, false); len(got) != 0 {
		t.Errorf("by the key: %+v", got)
	}
}

type sortedByPrice struct{ resource.Base[testapp.Product] }

func (sortedByPrice) Meta() resource.Meta { return resource.Meta{DefaultSort: "-price"} }

func (sortedByPrice) Table() []column.Column { return []column.Column{column.Text("name")} }

// A list may sort by money it doesn't show.
func TestAskedForMoneyTheListDoesNotShow(t *testing.T) {
	t.Parallel()

	var found problems.List
	built := screens.Build([]resource.Resource{sortedByPrice{}}, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	want := []indexes.Need{{Column: "price_amount", Why: "sorting"}}
	if got := indexes.Asked(built[0], "-price", nil, false); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
