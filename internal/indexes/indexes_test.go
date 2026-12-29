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
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestMissing(t *testing.T) {
	t.Parallel()

	sorted := []indexes.Need{{Column: "created_at", Why: "sorting"}}
	trashed := []indexes.Need{{Column: "created_at", Why: "sorting", Behind: true}}
	both := []indexes.Need{{Column: "stock", Why: "sorting"}, {Column: "stock", Why: "filtering"}}
	lacking := []indexes.Advice{{Table: "products", Column: "created_at", Why: "sorting", Line: `t.Index("created_at")`}}
	index := func(columns ...string) []string { return columns }

	for what, c := range map[string]struct {
		needs []indexes.Need
		have  [][]string
		want  []indexes.Advice
	}{
		"served first":                     {sorted, [][]string{index("created_at", "id")}, nil},
		"named in another case":            {sorted, [][]string{index("Created_At")}, nil},
		"behind deleted_at":                {trashed, [][]string{index("deleted_at", "created_at")}, nil},
		"behind it, where that is no help": {sorted, [][]string{index("deleted_at", "created_at")}, lacking},
		"behind something else":            {sorted, [][]string{index("status", "created_at")}, lacking},
		"third behind deleted_at":          {trashed, [][]string{index("deleted_at", "status", "created_at")}, lacking},
		"by the key":                       {[]indexes.Need{{Column: "id", Why: "sorting"}}, [][]string{index("id")}, nil},
		"by a unique index":                {sorted, [][]string{index("created_at")}, nil},
		"by an expression only":            {sorted, [][]string{index()}, lacking},
		"two needs on one column, once":    {both, nil, []indexes.Advice{{Table: "products", Column: "stock", Why: "sorting", Line: `t.Index("stock")`}}},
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

func built(t *testing.T, r resource.Resource) *screens.Screen {
	t.Helper()

	var found problems.List
	all := screens.Build([]resource.Resource{r, resource.Of[testapp.Category]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return all[0]
}

// Selects and yes/no filters have too few values for an index to help, and a
// search matches inside the text.
func TestNeeds(t *testing.T) {
	t.Parallel()

	want := []indexes.Need{
		{Column: "created_at", Why: "sorting"}, {Column: "name", Why: "sorting"}, {Column: "price_amount", Why: "sorting"},
		{Column: "category_id", Why: "filtering"}, {Column: "released_on", Why: "filtering"}, {Column: "stock", Why: "filtering"},
	}
	for _, dialect := range []db.Dialect{db.SQLite, db.Postgres, db.MySQL, db.MariaDB} {
		if got := indexes.Needs(built(t, indexedProducts{}), records.IndexingOn(dialect)); !slices.Equal(got, want) {
			t.Errorf("%v: got %+v, want %+v", dialect, got, want)
		}
	}
}

// A lone index on deleted_at makes SQLite sort the whole table, so none is
// asked for there. An index that leads with it serves a sort everywhere but on
// PostgreSQL.
func TestNeedsOfAListWithATrash(t *testing.T) {
	t.Parallel()

	for dialect, want := range map[db.Dialect]struct{ trash, behind bool }{
		db.SQLite:   {false, true},
		db.Postgres: {true, false},
		db.MySQL:    {true, true},
		db.MariaDB:  {false, true},
	} {
		asked := false
		for _, n := range indexes.Needs(built(t, resource.Of[testapp.Note]()), records.IndexingOn(dialect)) {
			if n.Column == "deleted_at" {
				asked = true
			} else if n.Behind != want.behind {
				t.Errorf("%v: %+v", dialect, n)
			}
		}
		if asked != want.trash {
			t.Errorf("%v: asks for deleted_at: %v, want %v", dialect, asked, want.trash)
		}
	}
}

type sparseProducts struct{ resource.Base[testapp.Product] }

func (sparseProducts) Meta() resource.Meta { return resource.Meta{DefaultSort: "-released_on"} }

func (sparseProducts) Table() []column.Column {
	return []column.Column{column.Decimal("weight").Sortable(), column.Date("released_on").Sortable()}
}

func (sparseProducts) Filters() []filter.Filter {
	return []filter.Filter{filter.DateRange("released_on")}
}

// A list puts empty values first or last, which a plain PostgreSQL index
// doesn't, so it is no help to a sort there.
func TestNeedsOfColumnsThatCanBeEmpty(t *testing.T) {
	t.Parallel()

	both := []indexes.Need{{Column: "released_on", Why: "sorting"}, {Column: "weight", Why: "sorting"}}
	for dialect, want := range map[db.Dialect][]indexes.Need{
		db.SQLite: both, db.MySQL: both, db.MariaDB: both,
		db.Postgres: {{Column: "released_on", Why: "filtering"}},
	} {
		if got := indexes.Needs(built(t, sparseProducts{}), records.IndexingOn(dialect)); !slices.Equal(got, want) {
			t.Errorf("%v: got %+v, want %+v", dialect, got, want)
		}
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
	all := screens.Build([]resource.Resource{indexedProducts{}, resource.Of[testapp.Category]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	want := []indexes.Need{{Column: "price_amount", Why: "sorting"}, {Column: "category_id", Why: "filtering"}}
	if got := indexes.Asked(all[0], records.IndexingOn(db.SQLite), "-price", []string{"status", "category"}, false); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := indexes.Asked(all[0], records.IndexingOn(db.SQLite), "-id", nil, false); len(got) != 0 {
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
	all := screens.Build([]resource.Resource{sortedByPrice{}}, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	want := []indexes.Need{{Column: "price_amount", Why: "sorting"}}
	if got := indexes.Asked(all[0], records.IndexingOn(db.SQLite), "-price", nil, false); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
