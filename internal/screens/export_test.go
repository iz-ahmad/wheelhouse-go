package screens_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// exported is the CSV file of an export, the headings first.
func exported(t *testing.T, a app, s *screens.Screen, e screens.Export) [][]string {
	t.Helper()

	e.Format = sheet.CSV
	keys, more, err := s.Exported(a.ctx, e, 1000)
	if err != nil || more {
		t.Fatal(err, more)
	}
	var out bytes.Buffer
	if err := s.WriteExport(a.ctx, e, keys, &out, nil); err != nil {
		t.Fatal(err)
	}
	read := csv.NewReader(&out)
	read.FieldsPerRecord = -1
	rows, err := read.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func same(a, b [][]string) bool {
	return slices.EqualFunc(a, b, func(x, y []string) bool { return slices.Equal(x, y) })
}

// down is one column of an export, without its heading.
func down(rows [][]string, at int) []string {
	var out []string
	for _, row := range rows[1:] {
		out = append(out, row[at])
	}

	return out
}

type listedForExport struct{ resource.Base[testapp.Product] }

func (listedForExport) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Number("stock").Sortable(),
		column.Boolean("active"),
		column.Text("description").HiddenByDefault(),
	}
}

func (listedForExport) Filters() []filter.Filter { return []filter.Filter{filter.NumberRange("stock")} }

func (listedForExport) Tabs() []tab.Tab {
	return []tab.Tab{tab.All(), tab.Where("live", func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return q.WhereEq("active", true)
	})}
}

func TestAnExportHoldsWhatTheListShows(t *testing.T) {
	t.Parallel()

	a := start(t)
	for i, name := range []string{"chair", "table", "desk", "chest", "shelf", "chime"} {
		p := product(name)
		p.Stock, p.Active = int64(i), i != 3
		create(t, a, p)
	}
	s := screen(t, listedForExport{})
	asked := screens.Request{Search: "ch", Tab: "live", Filters: []string{"stock:1.."}, Sort: "-stock"}

	got := exported(t, a, s, screens.Export{Request: asked})

	want := [][]string{{"Name", "Stock", "Active"}, {"chime", "5", "true"}}
	if !same(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if listed := values(list(t, a, s, asked), "name"); !slices.Equal(listed, down(got, 0)) {
		t.Errorf("the list has %v", listed)
	}

	// The columns asked for are written in the list's order, whatever theirs.
	got = exported(t, a, s, screens.Export{Columns: []string{"description", "name", "name", "password", "gone"}, Request: screens.Request{Sort: "name"}})
	if !slices.Equal(got[0], []string{"Name", "Description"}) || !slices.Equal(down(got, 0), []string{"chair", "chest", "chime", "desk", "shelf", "table"}) {
		t.Errorf("got %q", got)
	}

	var refused *screens.Refused
	if _, _, err := s.Exported(a.ctx, screens.Export{Columns: []string{"gone"}, Format: sheet.CSV}, 10); !errors.As(err, &refused) || refused.Message != "Show at least one column to export." {
		t.Errorf("no column: got %v", err)
	}
}

func TestAnExportTakesAtMostWhatItIsGiven(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, product("a"), product("b"), product("c"))
	s := screen(t, listedForExport{})

	for most, want := range map[int]struct {
		n    int
		more bool
	}{2: {2, true}, 3: {3, false}, 4: {3, false}} {
		keys, more, err := s.Exported(a.ctx, screens.Export{Format: sheet.CSV}, most)
		if err != nil || len(keys) != want.n || more != want.more {
			t.Errorf("most %d: got %v, %v, %v", most, keys, more, err)
		}
	}
}

type exportedKinds struct{ resource.Base[testapp.Product] }

func (exportedKinds) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.Text("description"),
		column.Badge("status").Labels(map[any]string{testapp.Live: "On sale"}),
		column.Money("price"),
		column.Decimal("weight").Currency("EUR"),
		column.Money("category_id").Currency("JPY").Label("Tag price"),
		column.Number("stock").Display(func(_ context.Context, v any) string { return fmt.Sprintf("%d pieces", v.(int64)) }),
		column.Boolean("active"),
		column.Date("released_on"),
		column.DateTime("created_at"),
		column.Text("category.name"),
	}
}

func TestExportedValues(t *testing.T) {
	t.Parallel()

	a := start(t)
	tools := &testapp.Category{TeamID: 1, Name: "tools"}
	create(t, a, tools)
	long := strings.Repeat("é", 5000)
	weight, err := numeric.Parse("1.125")
	if err != nil {
		t.Fatal(err)
	}
	released := date.Of(time.Date(2026, time.December, 29, 0, 0, 0, 0, time.UTC))
	full := &testapp.Product{
		Name: "full", Description: &long, Status: testapp.Live, Price: testapp.Money{Amount: 1999, Currency: "USD"},
		CategoryID: &tools.ID, Weight: &weight, Stock: 3, Active: true, ReleasedOn: &released,
		CreatedAt: time.Date(2025, time.March, 5, 18, 0, 0, 0, time.FixedZone("", 6*60*60)),
	}
	yen := product("yen")
	yen.Price, yen.Status = testapp.Money{Amount: 1999, Currency: "JPY"}, testapp.OutOfStock
	small := product("small")
	small.Price.Amount = -5
	small.CreatedAt = time.Date(2025, time.March, 4, 0, 0, 0, 0, time.UTC)
	yen.CreatedAt = time.Date(2025, time.March, 3, 0, 0, 0, 0, time.UTC)
	create(t, a, full, yen, small)

	// No column is sortable, so the order is the list's own: newest first.
	got := exported(t, a, screen(t, exportedKinds{}), screens.Export{})

	headings := []string{"Name", "Description", "Status", "Price", "Price currency", "Weight (EUR)", "Tag price (JPY)", "Stock", "Active", "Released on", "Created at (UTC)", "Category"}
	if !slices.Equal(got[0], headings) {
		t.Fatalf("got %q", got[0])
	}
	want := []string{"full", long, "On sale", "19.99", "USD", "1.125", strconv.FormatInt(tools.ID, 10), "3 pieces", "true", "2026-12-29", "2025-03-05T12:00:00Z", "tools"}
	if !slices.Equal(got[1], want) {
		t.Errorf("got %q", got[1])
	}
	if got[2][1] != "" || got[2][3] != "-0.05" || got[2][5] != "" || got[2][6] != "" || got[2][11] != "" {
		t.Errorf("empty and small: got %q", got[2])
	}
	if got[3][2] != "Out of stock" || got[3][3] != "1999" || got[3][4] != "JPY" {
		t.Errorf("yen: got %q", got[3])
	}
}

func TestExportedCents(t *testing.T) {
	t.Parallel()

	a := start(t)
	dinar, yen := product("a"), product("b")
	dinar.Price, yen.Price = testapp.Money{Amount: 1234, Currency: "KWD"}, testapp.Money{Amount: 1234, Currency: "JPY"}
	dinar.Stock = 5
	create(t, a, dinar, yen)

	got := exported(t, a, screen(t, inCents{}), screens.Export{Request: screens.Request{Sort: "name"}})

	want := [][]string{{"Name", "Price", "Price currency", "Stock (KWD)"}, {"a", "12.34", "KWD", "0.05"}, {"b", "1234", "JPY", "0.00"}}
	if !same(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

type ownProducts struct{ resource.Base[testapp.Product] }

func (ownProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: anyone, Export: anyone,
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.Where("stock", "<", int64(100))
		},
	}
}

func (ownProducts) Table() []column.Column {
	return []column.Column{column.Text("name").Sortable(), column.Text("category.name")}
}

func TestAnExportNeverLeavesTheScope(t *testing.T) {
	t.Parallel()

	a := start(t)
	ours, theirs := &testapp.Category{TeamID: 1, Name: "ours"}, &testapp.Category{TeamID: 2, Name: "theirs"}
	create(t, a, ours, theirs)
	mine, hidden, moving := product("mine"), product("hidden"), product("moving")
	mine.CategoryID, moving.CategoryID, hidden.Stock = &theirs.ID, &ours.ID, 100
	create(t, a, mine, hidden, moving)
	built := build(t, ownProducts{}, ownCategories{})
	s := built[0]
	key := func(id int64) string { return strconv.FormatInt(id, 10) }

	for name, keys := range map[string][]string{
		"a hidden key":       {key(hidden.ID), key(mine.ID)},
		"no such keys":       {key(hidden.ID + 100), "nope", "", key(mine.ID)},
		"a key listed twice": {key(mine.ID), key(mine.ID)},
	} {
		got := exported(t, a, s, screens.Export{Keys: keys})
		if !same(got, [][]string{{"Name", "Category"}, {"mine", ""}}) {
			t.Errorf("%s: got %q", name, got)
		}
	}
	for name, keys := range map[string][]string{"only a hidden one": {key(hidden.ID)}, "only nonsense": {"nope", "-1x"}} {
		if got := exported(t, a, s, screens.Export{Keys: keys}); len(got) != 1 {
			t.Errorf("%s: got %q", name, got)
		}
	}

	// A record that leaves the scope after it was picked is left out.
	e := screens.Export{Request: screens.Request{Sort: "name"}, Format: sheet.CSV}
	keys, _, err := s.Exported(a.ctx, e, 10)
	if err != nil || len(keys) != 2 {
		t.Fatal(keys, err)
	}
	if _, err := db.Table("products").WhereEq("id", moving.ID).Update(a.ctx, db.Values{"stock": 200}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := s.WriteExport(a.ctx, e, keys, &out, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Name,Category\r\nmine,\r\n" {
		t.Errorf("got %q", out.String())
	}

	var refused *screens.Refused
	if _, _, err := s.Exported(a.ctx, screens.Export{Keys: slices.Repeat([]string{"1"}, 101), Format: sheet.CSV}, 1000); !errors.As(err, &refused) {
		t.Errorf("101 keys: got %v", err)
	}
}

type exporting struct{ resource.Base[testapp.User] }

func TestAnExportNeverHoldsASecret(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-secret"})
	s := screen(t, exporting{})
	*a.sql = nil

	got := exported(t, a, s, screens.Export{Columns: []string{"name", "password", "remember_token"}})

	if !same(got, [][]string{{"Name"}, {"Ana"}}) || strings.Contains(strings.Join(*a.sql, "\n"), "password") {
		t.Errorf("got %q from\n%s", got, strings.Join(*a.sql, "\n"))
	}
}

func TestMayExport(t *testing.T) {
	t.Parallel()

	ctx := auth.WithUser(start(t).ctx, &testapp.User{ID: 1})
	for name, tt := range map[string]struct {
		s       *screens.Screen
		allowed bool
	}{
		"allowed":                {screen(t, ownProducts{}), true},
		"no Export":              {screen(t, ownCategories{}), false},
		"Export without ViewAny": {screen(t, closedExport{}), false},
		"no policy, AllowAll":    {screen(t, listedForExport{}), true},
	} {
		var denial *auth.Denial
		err := tt.s.MayExport(ctx)
		if tt.allowed && err != nil || !tt.allowed && !errors.As(err, &denial) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

type closedExport struct {
	resource.Base[testapp.Category]
}

func (closedExport) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{ViewAny: nobody, Export: anyone, AllRecords: true}
}

type binned struct{ resource.Base[testapp.Folder] }

func TestTheTrashExportsOnItsOwnTab(t *testing.T) {
	t.Parallel()

	a := start(t)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	kept, gone := &testapp.Folder{Name: "kept"}, &testapp.Folder{Name: "gone", DeletedAt: &at}
	create(t, a, kept, gone)
	s := screen(t, binned{})
	key := strconv.FormatInt(gone.ID, 10)

	for name, tt := range map[string]struct {
		e    screens.Export
		want []string
	}{
		"the list":                 {screens.Export{Columns: []string{"name"}}, []string{"kept"}},
		"the trash":                {screens.Export{Columns: []string{"name"}, Request: screens.Request{Tab: "trash"}}, []string{"gone"}},
		"a key of the trash":       {screens.Export{Columns: []string{"name"}, Keys: []string{key}}, nil},
		"a selection of the trash": {screens.Export{Columns: []string{"name"}, Keys: []string{key}, Request: screens.Request{Tab: "trash"}}, []string{"gone"}},
	} {
		if got := down(exported(t, a, s, tt.e), 0); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestAnExportStopsWhenItsReaderDoes(t *testing.T) {
	t.Parallel()

	a := start(t)
	rows := make([]db.Values, 1203)
	for i := range rows {
		rows[i] = db.Values{"team_id": 1, "name": fmt.Sprintf("c%05d", i)}
	}
	if err := db.Table("categories").Insert(a.ctx, rows[:600]...); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("categories").Insert(a.ctx, rows[600:]...); err != nil {
		t.Fatal(err)
	}
	s := screen(t, ownCategories{})
	e := screens.Export{Request: screens.Request{Sort: "-name"}, Columns: []string{"name"}, Format: sheet.CSV}
	keys, _, err := s.Exported(a.ctx, e, 2000)
	if err != nil || len(keys) != 1203 {
		t.Fatal(len(keys), err)
	}

	var out bytes.Buffer
	var done []int
	*a.sql = nil
	if err := s.WriteExport(a.ctx, e, keys, &out, func(n int) error { done = append(done, n); return nil }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(done, []int{500, 1000, 1203}) || len(*a.sql) != 3 {
		t.Errorf("progress %v, %d statements", done, len(*a.sql))
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\r\n"), "\r\n")
	if len(lines) != 1204 || lines[1] != "c01202" || lines[1203] != "c00000" {
		t.Errorf("got %d lines, %q to %q", len(lines), lines[1], lines[len(lines)-1])
	}

	stop := errors.New("enough")
	*a.sql = nil
	if err := s.WriteExport(a.ctx, e, keys, &out, func(int) error { return stop }); !errors.Is(err, stop) || len(*a.sql) != 1 {
		t.Errorf("got %v after %d statements", err, len(*a.sql))
	}
}

func TestAnExportsName(t *testing.T) {
	t.Parallel()

	a := start(t)
	got := screen(t, listedForExport{}).ExportName(a.ctx, sheet.Excel)

	if want := "products-" + date.Now(a.ctx).Format(time.DateOnly) + ".xlsx"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

type measured struct{ resource.Base[testapp.Meeting] }

func (measured) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Number("ratio")}
}

func TestAnExportedFloatIsANumberInExcel(t *testing.T) {
	t.Parallel()

	a := start(t)
	ratio := 1.1
	ratio *= 3
	create(t, a, &testapp.Meeting{Name: "a", Ratio: &ratio})
	s := screen(t, measured{})
	e := screens.Export{Format: sheet.Excel}
	keys, _, err := s.Exported(a.ctx, e, 10)
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := s.WriteExport(a.ctx, e, keys, &out, nil); err != nil {
		t.Fatal(err)
	}

	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := fs.ReadFile(z, "xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rows), "<c><v>3.3</v></c>") {
		t.Errorf("got %s", rows)
	}
}
