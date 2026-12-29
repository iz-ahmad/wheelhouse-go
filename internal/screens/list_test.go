package screens_test

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// app is a database and the statements run against it.
type app struct {
	ctx context.Context
	sql *[]string
}

func start(t *testing.T) app {
	t.Helper()

	var statements []string
	options := testapp.Options(nil)
	options.QueryListener = func(_ context.Context, q db.ExecutedQuery) { statements = append(statements, q.SQL) }
	client := laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase)

	return app{ctx: auth.WithUser(client.Context(), &testapp.User{ID: 1}), sql: &statements}
}

func create[T any](t *testing.T, a app, records ...*T) {
	t.Helper()

	for _, record := range records {
		if err := model.Create(a.ctx, record); err != nil {
			t.Fatal(err)
		}
	}
}

func product(name string) *testapp.Product {
	return &testapp.Product{Name: name, Status: testapp.Draft, Price: testapp.Money{Amount: 100, Currency: "EUR"}}
}

func list(t *testing.T, a app, s *screens.Screen, req screens.Request) screens.List {
	t.Helper()

	if req.Page.Size == 0 {
		req.Page = pagination.Page{Number: max(req.Page.Number, 1), Size: 25}
	}
	got, err := s.List(a.ctx, req)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// values is one column of the list, with "-" for null.
func values(l screens.List, column string) []string {
	var got []string
	for _, row := range l.Rows {
		if v := row.Cells[column].Value; v != nil {
			got = append(got, *v)
		} else {
			got = append(got, "-")
		}
	}

	return got
}

func screen(t *testing.T, r resource.Resource) *screens.Screen {
	t.Helper()

	return build(t, r)[0]
}

func TestSearchIsLiteralAndIgnoresCase(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("50% off"), product("500 off"), product("Alpha"))
	s := screen(t, resource.Of[testapp.Product]())

	for search, want := range map[string]int{"50%": 1, "_": 0, "ALPHA": 1, "  alpha  ": 1, "": 3, "   ": 3} {
		got := list(t, a, s, screens.Request{Search: search})
		if len(got.Rows) != want || got.Total == nil || got.Total.N != want {
			t.Errorf("%q: got %d rows, total %v, want %d", search, len(got.Rows), got.Total, want)
		}
	}
}

// PostgreSQL refuses a NUL byte and broken UTF-8, so the search drops them.
func TestSearchSurvivesBrokenText(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("Alpha"), product("Beta"))
	s := screen(t, resource.Of[testapp.Product]())

	for _, search := range []string{"al\x00pha", "al\xffpha"} {
		if got := values(list(t, a, s, screens.Request{Search: search}), "name"); !slices.Equal(got, []string{"Alpha"}) {
			t.Errorf("%q: got %v", search, got)
		}
	}
	if got := list(t, a, s, screens.Request{Search: "\x00"}); len(got.Rows) != 2 {
		t.Errorf("a search of only broken text: got %d rows", len(got.Rows))
	}
}

// A paste can carry tabs and line breaks between words.
func TestSearchReadsPastedBreaksAsSpaces(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("Alpha Beta"), product("Alphabet"))
	s := screen(t, resource.Of[testapp.Product]())

	for _, search := range []string{"alpha\tbeta", "alpha\nbeta", "alpha\r\nbeta", "\talpha beta\n"} {
		if got := values(list(t, a, s, screens.Request{Search: search}), "name"); !slices.Equal(got, []string{"Alpha Beta"}) {
			t.Errorf("%q: got %v", search, got)
		}
	}
}

func TestALongSearchIsCut(t *testing.T) {
	t.Parallel()

	got := screens.CleanSearch(strings.Repeat("é", 500))

	if got != strings.Repeat("é", 200) {
		t.Errorf("got %d bytes", len(got))
	}
}

func TestSearchCoversEverySearchableColumn(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a,
		&testapp.User{Name: "Ana", Email: "ana@example.com", Password: "x"},
		&testapp.User{Name: "Ben", Email: "ben@ana.test", Password: "x"},
		&testapp.User{Name: "Cy", Email: "cy@example.com", Password: "x"},
	)

	got := list(t, a, screen(t, searchableUsers{}), screens.Request{Search: "ana", Sort: "name"})

	if names := values(got, "name"); !slices.Equal(names, []string{"Ana", "Ben"}) {
		t.Errorf("got %v", names)
	}
}

type searchableUsers struct{ resource.Base[testapp.User] }

func (searchableUsers) Table() []column.Column {
	return []column.Column{column.Text("name").Sortable().Searchable(), column.Text("email").Searchable()}
}

func teamOne(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
	return q.WhereEq("team_id", 1)
}

func anyone() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return nil }
}

func nobody() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return auth.Deny("No.") }
}

type ownCategories struct {
	resource.Base[testapp.Category]
}

func (ownCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{ViewAny: anyone, Scope: teamOne}
}

type hiddenCategories struct {
	resource.Base[testapp.Category]
}

func (hiddenCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{ViewAny: nobody, AllRecords: true}
}

func TestSearchStaysInsideTheScope(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.Category{TeamID: 1, Name: "Tools"}, &testapp.Category{TeamID: 2, Name: "Tools"})

	got := list(t, a, screen(t, ownCategories{}), screens.Request{Search: "tools"})

	if len(got.Rows) != 1 || got.Total == nil || got.Total.N != 1 {
		t.Errorf("got %d rows, total %v", len(got.Rows), got.Total)
	}
}

func TestSortingIsStable(t *testing.T) {
	t.Parallel()

	a := start(t)
	for range 30 {
		create(t, a, product("Same"))
	}
	s := screen(t, resource.Of[testapp.Product]())

	for _, sort := range []string{"name", "-name"} {
		seen := map[string]bool{}
		for page := 1; page <= 3; page++ {
			got := list(t, a, s, screens.Request{Sort: sort, Page: pagination.Page{Number: page, Size: 10}})
			for _, row := range got.Rows {
				seen[row.Key] = true
			}
			if got.Sort != sort || got.More != (page < 3) {
				t.Errorf("page %d: got sort %q, more %v", page, got.Sort, got.More)
			}
		}
		if len(seen) != 30 {
			t.Errorf("%s: got %d different records on three pages", sort, len(seen))
		}
	}
}

type priced struct{ resource.Base[testapp.Product] }

func (priced) Meta() resource.Meta { return resource.Meta{DefaultSort: "-price"} }

func TestSorting(t *testing.T) {
	t.Parallel()

	a := start(t)
	for i, name := range []string{"b", "c", "a"} {
		p := product(name)
		p.Price.Amount = int64(10 - i)
		create(t, a, p)
	}

	for name, tt := range map[string]struct {
		resource resource.Resource
		sort     string
		used     string
		want     []string
	}{
		"up":                        {resource.Of[testapp.Product](), "name", "name", []string{"a", "b", "c"}},
		"down":                      {resource.Of[testapp.Product](), "-name", "-name", []string{"c", "b", "a"}},
		"money by its amount":       {resource.Of[testapp.Product](), "price", "price", []string{"a", "c", "b"}},
		"a money struct as default": {priced{}, "", "-price", []string{"b", "c", "a"}},
		"a default off the table":   {resource.Of[testapp.Product]().Only("name"), "", "-created_at", nil},
	} {
		got := list(t, a, screen(t, tt.resource), screens.Request{Sort: tt.sort})
		if got.Sort != tt.used || tt.want != nil && !slices.Equal(values(got, "name"), tt.want) {
			t.Errorf("%s: got %v sorted by %q", name, values(got, "name"), got.Sort)
		}
	}
}

func TestAnUnknownSortUsesTheDefault(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("Alpha"))
	s := screen(t, resource.Of[testapp.Product]())

	for _, sort := range []string{"", "-", "nope", "-api_token", "price_amount", "category.name", "name; drop table products", "--name"} {
		if got := list(t, a, s, screens.Request{Sort: sort}); got.Sort != "-created_at" {
			t.Errorf("%q: sorted by %q", sort, got.Sort)
		}
	}
}

type uncounted struct{ resource.Base[testapp.Product] }

func (uncounted) Meta() resource.Meta { return resource.Meta{Total: resource.NoTotal} }

func TestNoTotalCountsNothing(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("a"), product("b"), product("c"))
	*a.sql = nil

	got := list(t, a, screen(t, uncounted{}), screens.Request{Page: pagination.Page{Number: 1, Size: 2}})

	if got.Total != nil || !got.More || len(got.Rows) != 2 {
		t.Errorf("got %d rows, total %v, more %v", len(got.Rows), got.Total, got.More)
	}
	if strings.Contains(strings.ToLower(strings.Join(*a.sql, "\n")), "count(") {
		t.Errorf("it counted: %v", *a.sql)
	}
}

func TestAPagePastTheEndIsEmpty(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("a"))
	s := screen(t, resource.Of[testapp.Product]())

	got := list(t, a, s, screens.Request{Page: pagination.Page{Number: 1 << 40, Size: 25}})

	if got.Rows == nil || len(got.Rows) != 0 || got.More || got.Total == nil || got.Total.N != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestSecretsAreNeverSelected(t *testing.T) {
	t.Parallel()

	a := start(t)
	token := "tok-1234567890"
	p := product("Alpha")
	p.APIToken, p.CostNote = &token, "cost-only-us"
	create(t, a, p)
	*a.sql = nil

	got := list(t, a, screen(t, resource.Of[testapp.Product]()), screens.Request{})

	for _, statement := range *a.sql {
		for _, column := range []string{"api_token", "cost_note", "description", "*"} {
			if strings.Contains(statement, column) && !strings.Contains(statement, "count(*)") {
				t.Errorf("selects %s: %s", column, statement)
			}
		}
	}
	if printed := fmt.Sprintf("%+v", got.Rows); strings.Contains(printed, token) || strings.Contains(printed, "cost-only-us") {
		t.Errorf("got %s", printed)
	}
}

func TestARelatedNameFollowsItsOwnPolicy(t *testing.T) {
	t.Parallel()

	a := start(t)
	mine, theirs := &testapp.Category{TeamID: 1, Name: "Mine"}, &testapp.Category{TeamID: 2, Name: "Theirs"}
	create(t, a, mine, theirs)
	for i, category := range []*int64{&mine.ID, &theirs.ID, nil} {
		p := product(strconv.Itoa(i))
		p.CategoryID = category
		create(t, a, p)
	}

	for name, tt := range map[string]struct {
		categories []resource.Resource
		want       []string
	}{
		"its scope":                 {[]resource.Resource{ownCategories{}}, []string{"Mine", "-", "-"}},
		"refused":                   {[]resource.Resource{hiddenCategories{}}, []string{"-", "-", "-"}},
		"open under AllowAll":       {[]resource.Resource{resource.Of[testapp.Category]()}, []string{"Mine", "Theirs", "-"}},
		"no resource for the model": {nil, []string{"Mine", "Theirs", "-"}},
	} {
		built := build(t, append([]resource.Resource{resource.Of[testapp.Product]()}, tt.categories...)...)

		got := values(list(t, a, built[0], screens.Request{Sort: "name"}), "category.name")

		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestAPageOfRelatedNamesIsOneQuery(t *testing.T) {
	t.Parallel()

	a := start(t)
	var categories []int64
	for i := range 10 {
		c := &testapp.Category{TeamID: 1, Name: strconv.Itoa(i)}
		create(t, a, c)
		categories = append(categories, c.ID)
	}
	for i := range 25 {
		p := product(strconv.Itoa(i))
		p.CategoryID = &categories[i%10]
		create(t, a, p)
	}

	for name, resources := range map[string][]resource.Resource{
		"with its resource": {resource.Of[testapp.Product](), ownCategories{}},
		"without one":       {resource.Of[testapp.Product]()},
	} {
		built := build(t, resources...)
		*a.sql = nil

		list(t, a, built[0], screens.Request{})

		if len(*a.sql) != 3 {
			t.Errorf("%s: got %d statements, want the count, the page and the categories:\n%s", name, len(*a.sql), strings.Join(*a.sql, "\n"))
		}
	}
}

type cells struct{ resource.Base[testapp.Product] }

func (cells) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.Text("description"),
		column.Badge("status").
			Tones(map[any]column.Tone{testapp.OutOfStock: column.Negative, "live": column.Positive}).
			Labels(map[any]string{testapp.Live: "On sale"}),
		column.Money("price"),
		column.Decimal("weight").Currency("EUR"),
		column.Number("stock"),
		column.Money("category_id").Currency("JPY"),
		column.Boolean("active"),
		column.Date("released_on").Since(),
		column.DateTime("created_at"),
	}
}

func TestCells(t *testing.T) {
	t.Parallel()

	a := start(t)
	text := strings.Repeat("é", 301)
	weight, err := numeric.Parse("1.125")
	if err != nil {
		t.Fatal(err)
	}
	released, category := date.Of(time.Date(2026, time.December, 24, 0, 0, 0, 0, time.UTC)), int64(7)
	full := &testapp.Product{
		Name: "a", Description: &text, Status: testapp.OutOfStock, Price: testapp.Money{Amount: 1999, Currency: "EUR"},
		CategoryID: &category, Weight: &weight, Stock: 9007199254740993, Active: true, ReleasedOn: &released,
		CreatedAt: time.Date(2026, time.December, 24, 12, 0, 0, 0, time.FixedZone("", 2*60*60)),
	}
	empty := product("b")
	empty.Status = testapp.Live
	create(t, a, full, empty)

	got := list(t, a, screen(t, cells{}), screens.Request{Sort: "-id"})
	sorted := got.Rows
	if len(sorted) != 2 {
		t.Fatalf("got %d rows", len(sorted))
	}
	first := sorted[0].Cells
	if *first["name"].Value != "a" {
		first = sorted[1].Cells
	}

	for name, want := range map[string]screens.Cell{
		"description": {Value: ptr(strings.Repeat("é", 300) + "…")},
		"status":      {Value: ptr("out_of_stock"), Label: "Out of stock", Tone: "negative"},
		"price":       {Value: ptr("1999"), Currency: "EUR"},
		"weight":      {Value: ptr("1.125"), Currency: "EUR"},
		"stock":       {Value: ptr("9007199254740993")},
		"category_id": {Value: ptr("7"), Currency: "JPY"},
		"active":      {Value: ptr("true")},
		"released_on": {Value: ptr("2026-12-24")},
		"created_at":  {Value: ptr("2026-12-24T10:00:00Z")},
	} {
		if cell := first[name]; !equal(cell, want) {
			t.Errorf("%s: got %s, want %s", name, show(cell), show(want))
		}
	}
	for _, row := range sorted {
		if *row.Cells["name"].Value != "b" {
			continue
		}
		if s := row.Cells["status"]; s.Label != "On sale" || s.Tone != "positive" {
			t.Errorf("live: got %s", show(s))
		}
		for _, name := range []string{"description", "weight", "category_id", "released_on"} {
			if c := row.Cells[name]; c.Value != nil || c.Currency != "" || c.Label != "" {
				t.Errorf("empty %s: got %s", name, show(c))
			}
		}
	}
}

type displayed struct{ resource.Base[testapp.Product] }

func (displayed) Table() []column.Column {
	return []column.Column{
		column.Number("stock").Display(func(_ context.Context, v any) string { return fmt.Sprintf("%d pieces", v.(int64)) }),
		column.Money("price").Display(func(_ context.Context, v any) string { return v.(testapp.Money).Currency }),
		column.Text("description").Display(func(context.Context, any) string { return "written" }),
	}
}

func TestDisplayWritesTheValue(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := product("a")
	p.Stock = 3
	create(t, a, p)

	got := list(t, a, screen(t, displayed{}), screens.Request{}).Rows[0].Cells

	if !equal(got["stock"], screens.Cell{Value: ptr("3 pieces")}) || !equal(got["price"], screens.Cell{Value: ptr("EUR")}) || got["description"].Value != nil {
		t.Errorf("got %s, %s, %s", show(got["stock"]), show(got["price"]), show(got["description"]))
	}
}

type legacy struct {
	model.Model
	ID   int64
	Name sql.NullString
}

func TestNullTypesAreEmptyWhenNull(t *testing.T) {
	t.Parallel()

	a := start(t)
	if _, err := db.Unprepared(a.ctx, "drop table if exists legacies"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Unprepared(a.ctx, "create table legacies (id bigint primary key, name varchar(20))"); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{"insert into legacies (id, name) values (1, 'kept')", "insert into legacies (id, name) values (2, null)"} {
		if _, err := db.Unprepared(a.ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	got := list(t, a, screen(t, resource.Of[legacy]()), screens.Request{Sort: "name"})

	if names := values(got, "name"); len(names) != 2 || !slices.Contains(names, "kept") || !slices.Contains(names, "-") {
		t.Errorf("got %v", names)
	}
}

type authored struct{ resource.Base[testapp.Post] }

func (authored) Table() []column.Column {
	return []column.Column{column.Text("title"), column.Text("author.name")}
}

// A related model without a resource is still asked only for what is shown.
func TestARelatedModelsSecretsStayInTheDatabase(t *testing.T) {
	t.Parallel()

	a := start(t)
	user := &testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-secret"}
	create(t, a, user)
	create(t, a, &testapp.Post{AuthorID: user.ID, Title: "Hello", Price: testapp.Money{Currency: "EUR"}})

	for name, resources := range map[string][]resource.Resource{
		"without a resource": {authored{}},
		"with one":           {authored{}, resource.Of[testapp.User]()},
	} {
		built := build(t, resources...)
		*a.sql = nil

		got := values(list(t, a, built[0], screens.Request{}), "author.name")

		statements := strings.Join(*a.sql, "\n")
		if !slices.Equal(got, []string{"Ana"}) || strings.Contains(statements, "password") || strings.Contains(statements, "email") {
			t.Errorf("%s: got %v from\n%s", name, got, statements)
		}
	}
}

type remark struct {
	model.Model
	ID      int64
	Name    string
	TagName *string
	Tag     *testapp.Tag `model:"belongs_to,foreign_key=tag_name,owner_key=name"`
}

// A relationship may join on another column than the related key.
func TestARelatedNameFollowsTheOwnerKey(t *testing.T) {
	t.Parallel()

	a := start(t)
	for _, statement := range []string{"drop table if exists remarks", "create table remarks (id bigint primary key, name varchar(20), tag_name varchar(20))", "insert into remarks (id, name, tag_name) values (1, 'r', 'go')"} {
		if _, err := db.Unprepared(a.ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	create(t, a, &testapp.Tag{Name: "go"})

	got := values(list(t, a, screen(t, resource.Of[remark]().Only("name", "tag.name")), screens.Request{}), "tag.name")

	if !slices.Equal(got, []string{"go"}) {
		t.Errorf("got %v", got)
	}
}

func ptr(s string) *string { return &s }

func equal(a, b screens.Cell) bool {
	return (a.Value == nil) == (b.Value == nil) && (a.Value == nil || *a.Value == *b.Value) &&
		a.Label == b.Label && a.Tone == b.Tone && a.Currency == b.Currency
}

func show(c screens.Cell) string {
	value := "null"
	if c.Value != nil {
		value = strconv.Quote(*c.Value)
	}

	return fmt.Sprintf("{%s %q %q %q}", value, c.Label, c.Tone, c.Currency)
}

func TestAKeyOnlyTheDatabaseReadsIsWrittenByItsValue(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[serialled]())[0]

	if got := screens.Text(reflect.ValueOf(serialled{ID: serial{"A-1"}}), s.Model.Key); got != "A-1" {
		t.Errorf("got %q", got)
	}
}

type inCents struct{ resource.Base[testapp.Product] }

func (inCents) Table() []column.Column {
	return []column.Column{column.Text("name").Sortable(), column.Money("price").Cents(), column.Money("stock").Currency("KWD").Cents()}
}

func TestACentsColumnSendsItsDecimals(t *testing.T) {
	t.Parallel()

	a := start(t)
	dinar, yen := product("a"), product("b")
	dinar.Price.Currency, yen.Price.Currency = "KWD", "JPY"
	create(t, a, dinar, yen)

	got := list(t, a, screen(t, inCents{}), screens.Request{Sort: "name"})
	plain := list(t, a, screen(t, resource.Of[testapp.Product]()), screens.Request{Sort: "name"})

	for _, tt := range []struct {
		name string
		cell screens.Cell
		want int
	}{
		{"dinar", got.Rows[0].Cells["price"], 2},
		{"yen", got.Rows[1].Cells["price"], 0},
		{"a column's own currency", got.Rows[1].Cells["stock"], 2},
	} {
		if tt.cell.Decimals == nil || *tt.cell.Decimals != tt.want {
			t.Errorf("%s: got %+v", tt.name, tt.cell)
		}
	}
	if cell := plain.Rows[0].Cells["price"]; cell.Decimals != nil {
		t.Errorf("without Cents: got %d", *cell.Decimals)
	}
}
