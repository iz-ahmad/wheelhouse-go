package records_test

import (
	"context"
	"io"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

const million = 1_000_000

type largeSamples struct {
	resource.Base[testapp.Sample]
	paging resource.Paging
}

func (l largeSamples) Meta() resource.Meta {
	return resource.Meta{Paging: l.paging, Total: resource.CappedTotal, DefaultSort: "-taken_at"}
}

// inserted fills the table with a row a second, in the database itself.
func inserted(t *testing.T, ctx context.Context) {
	t.Helper()

	count := strconv.Itoa(million)
	var statements []string
	switch db.From(ctx).Dialect() {
	case db.SQLite:
		statements = []string{
			"with recursive n(i) as (select 1 union all select i + 1 from n where i < " + count + ") " +
				"insert into samples (id, day, amount, taken_at, memo, level) " +
				"select i, '2026-01-01', i % 1000, datetime('2026-01-01', '+' || i || ' seconds'), '', 0 from n",
		}
	case db.Postgres:
		statements = []string{
			"insert into samples (id, day, amount, taken_at, memo, level) " +
				"select i, date '2026-01-01', i % 1000, timestamp '2026-01-01' + i * interval '1 second', '', 0 " +
				"from generate_series(1, " + count + ") as n(i)",
			"analyze samples",
		}
	default:
		t.Skip("measured on SQLite and PostgreSQL")
	}
	for _, statement := range statements {
		if _, err := db.Unprepared(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
}

// A large table's pages, first and far in, stay fast.
func TestAPageOfAMillionRowsIsFast(t *testing.T) {
	t.Parallel()
	if os.Getenv("WHEELHOUSE_SCALE") != "1" {
		t.Skip("set WHEELHOUSE_SCALE=1 to measure a list of a million rows")
	}

	ctx := auth.WithUser(testapp.New(t, nil).Context(), &testapp.User{ID: 1})
	inserted(t, ctx)
	built := func(paging resource.Paging) *screens.Screen {
		var found problems.List
		all := screens.Build([]resource.Resource{largeSamples{paging: paging}},
			screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
		if err := found.Err(); err != nil {
			t.Fatal(err)
		}

		return all[0]
	}
	cursors, numbers := built(resource.CursorPaging), built(resource.NumberedPaging)

	// The cursor of the page after the middle row, newest first.
	first, err := cursors.List(ctx, screens.Request{Page: pagination.Page{Number: 1, Size: 25}})
	if err != nil {
		t.Fatal(err)
	}
	middle := opened(t, ctx, first.Next)
	middle.Values["samples.id"] = million / 2
	middle.Values["samples.taken_at"] = time.Date(2026, 1, 1, 0, 0, million/2, 0, time.UTC)

	// measured reads one page 50 times over, and fails over 50 ms at the 95th
	// percentile.
	measured := func(what string, s *screens.Screen, req screens.Request, key int) {
		t.Helper()

		var took []time.Duration
		for range 50 {
			start := time.Now() //nolint:forbidigo // measures the real clock
			list, err := s.List(ctx, req)
			took = append(took, time.Since(start))
			if err != nil {
				t.Fatal(err)
			}
			if len(list.Rows) != 25 || list.Rows[0].Key != strconv.Itoa(key) || list.Total == nil || !list.Total.More {
				t.Fatalf("%s: %d rows from %s, total %+v", what, len(list.Rows), list.Rows[0].Key, list.Total)
			}
		}
		slices.Sort(took)
		t.Logf("%s: median %v, p95 %v", what, took[24], took[47])
		if took[47] > 50*time.Millisecond {
			t.Errorf("%s: p95 %v", what, took[47])
		}
	}

	page := func(number int, cursor string) screens.Request {
		return screens.Request{Page: pagination.Page{Number: number, Size: 25}, Cursor: cursor}
	}
	measured("by cursor, the first page", cursors, page(1, ""), million)
	measured("by cursor, after 500,000 rows", cursors, page(1, sealed(t, ctx, middle.String())), million/2-1)
	for number := 1; number <= 10; number++ {
		measured("numbered page "+strconv.Itoa(number), numbers, page(number, ""), million-25*(number-1))
	}
}

func samplesScreen(t *testing.T, r resource.Resource) *screens.Screen {
	t.Helper()

	var found problems.List
	built := screens.Build([]resource.Resource{r}, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return built[0]
}

func heap() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	return stats.HeapAlloc
}

type counter struct{ n int }

func (c *counter) Write(p []byte) (int, error) {
	c.n += len(p)

	return len(p), nil
}

// exportAll writes every record and returns the most the heap held at the end
// of a part, after sample.
func exportAll(t *testing.T, ctx context.Context, s *screens.Screen, f sheet.Format, most int, w io.Writer, sample func() uint64) (rows int, peak uint64) {
	t.Helper()

	e := screens.Export{Columns: []string{"id", "day", "amount", "taken_at", "memo", "level"}, Format: f}
	keys, more, err := s.Exported(ctx, e, most)
	if err != nil || more {
		t.Fatal(more, err)
	}
	if err := s.WriteExport(ctx, e, keys, w, func(int) error {
		peak = max(peak, sample())

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	return len(keys), peak
}

// Not parallel: other tests would be measured too.
func TestExportMemoryDoesNotGrowWithTheTable(t *testing.T) {
	ctx := auth.WithUser(testapp.New(t, nil).Context(), &testapp.User{ID: 1})
	s := samplesScreen(t, largeSamples{})
	memo := strings.Repeat("m", 1000)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	filled := 0
	fill := func(to int) {
		t.Helper()

		for filled < to {
			var rows []db.Values
			for range 500 {
				filled++
				rows = append(rows, db.Values{"id": filled, "day": "2026-01-01", "amount": filled % 1000,
					"taken_at": day.Add(time.Duration(filled) * time.Second), "memo": memo, "level": 0})
			}
			if err := db.Table("samples").Insert(ctx, rows...); err != nil {
				t.Fatal(err)
			}
		}
	}
	live := func() uint64 {
		runtime.GC()

		return heap()
	}

	formats := []sheet.Format{sheet.CSV, sheet.Excel}
	// How far the live heap rose above where it was before the export.
	grew := func(f sheet.Format) int64 {
		t.Helper()

		before := live()
		var written counter
		rows, peak := exportAll(t, ctx, s, f, filled, &written, live)
		if rows != filled || f == sheet.CSV && written.n < filled*len(memo) {
			t.Fatalf("%s: %d rows in %d bytes, of %d", f, rows, written.n, filled)
		}

		return int64(peak) - int64(before) //nolint:gosec // A heap is far below the limit.
	}

	small := map[sheet.Format]int64{}
	fill(2_000)
	for _, f := range formats {
		small[f] = grew(f)
	}
	fill(20_000)
	for _, f := range formats {
		large := grew(f)
		t.Logf("%s: %d KB for 2,000 rows, %d KB for 20,000", f, small[f]/1024, large/1024)
		if large-small[f] > 5<<20 {
			t.Errorf("%s: the export holds %d KB for 2,000 rows and %d KB for 20,000", f, small[f]/1024, large/1024)
		}
	}
}

func TestAMillionRowsExportInLittleMemory(t *testing.T) {
	if os.Getenv("WHEELHOUSE_SCALE") != "1" {
		t.Skip("set WHEELHOUSE_SCALE=1 to export a million rows")
	}

	ctx := auth.WithUser(testapp.New(t, nil).Context(), &testapp.User{ID: 1})
	inserted(t, ctx)
	s := samplesScreen(t, largeSamples{})

	for _, format := range []sheet.Format{sheet.CSV, sheet.Excel} {
		runtime.GC()
		start := time.Now() //nolint:forbidigo // measures the real clock
		rows, peak := exportAll(t, ctx, s, format, million, io.Discard, heap)
		t.Logf("%s: %d rows in %v, heap %d MB at most", format, rows, time.Since(start), peak>>20)
		if rows != million || peak > 150<<20 {
			t.Errorf("%s: %d rows, heap %d MB", format, rows, peak>>20)
		}
	}
}

type largePosts struct{ resource.Base[testapp.Post] }

func (largePosts) Meta() resource.Meta {
	return resource.Meta{Total: resource.CappedTotal, DefaultSort: "-id"}
}

func (largePosts) Table() []column.Column {
	return []column.Column{
		column.Number("id").Sortable(), column.Text("title"), column.Text("body"), column.Number("team_id"), column.Money("price"),
	}
}

func (largePosts) Filters() []filter.Filter {
	return []filter.Filter{filter.NumberRange("price").Currency("EUR")}
}

// posted fills the table with a million posts, half of them with a comment.
func posted(t *testing.T, ctx context.Context) {
	t.Helper()

	count, half := strconv.Itoa(million), strconv.Itoa(million/2)
	posts := "insert into posts (id, team_id, author_id, title, body, price_amount, price_currency) "
	comments := "insert into comments (id, post_id, body) "
	row := "i, i % 10, 1, 'post ' || i, case when i % 2 = 0 then 'x' end, i % 1000, 'EUR'"
	var statements []string
	switch db.From(ctx).Dialect() {
	case db.SQLite:
		series := func(to string) string {
			return "with recursive n(i) as (select 1 union all select i + 1 from n where i < " + to + ") "
		}
		statements = []string{
			series(count) + posts + "select " + row + " from n",
			series(half) + comments + "select i, i * 2, 'c' from n",
		}
	case db.Postgres:
		statements = []string{
			posts + "select " + row + " from generate_series(1, " + count + ") as n(i)",
			comments + "select i, i * 2, 'c' from generate_series(1, " + half + ") as n(i)",
		}
	default:
		t.Skip("measured on SQLite and PostgreSQL")
	}
	// The guide says to index what a count reads.
	statements = append(statements, "create index comments_post on comments (post_id)")
	if db.From(ctx).Dialect() == db.Postgres {
		statements = append(statements, "analyze posts", "analyze comments")
	}
	for _, statement := range statements {
		if _, err := db.Unprepared(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
}

// Twenty conditions in three levels, three of them counting related records.
const heavy = `{"all":[
	["title","contains","post"], ["title","lacks","zzz"], ["title","starts","post"], ["title","is_not","post"],
	["team_id","between","0.."], ["team_id","outside","99..99"], ["price","between","0.."], ["price","outside","5000.."],
	["comments","count","..5"],
	{"any":[
		["body","empty"], ["body","contains","x"], ["body","ends","zzz"], ["comments","count","1.."],
		{"all":[
			["title","contains","1"], ["title","lacks","q"], ["team_id","between","..9"], ["body","filled"],
			["price","between","..10000"], ["comments","count","..0"], ["title","ends","7"]
		]}
	]}
]}`

func TestAnExpressionOverAMillionRows(t *testing.T) {
	if os.Getenv("WHEELHOUSE_SCALE") != "1" {
		t.Skip("set WHEELHOUSE_SCALE=1 to filter a million rows")
	}

	ctx := auth.WithUser(testapp.New(t, nil).Context(), &testapp.User{ID: 1})
	posted(t, ctx)
	var found problems.List
	built := screens.Build([]resource.Resource{largePosts{}, resource.Of[testapp.Comment]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	// The first matches many rows, so a page and a capped count stop early. The
	// second matches ten, so the whole table is read.
	rare := strings.TrimSuffix(strings.Replace(heavy, `["price","outside","5000.."],`, "", 1), "]}") + `,["title","ends","99999"]]}`
	for what, c := range map[string]struct {
		where string
		rows  int
		more  bool
	}{"matching many": {heavy, 25, true}, "matching ten": {rare, 10, false}} {
		var took []time.Duration
		for range 5 {
			start := time.Now() //nolint:forbidigo // measures the real clock
			list, err := built[0].List(ctx, screens.Request{Where: c.where, Page: pagination.Page{Number: 1, Size: 25}})
			took = append(took, time.Since(start))
			if err != nil {
				t.Fatal(err)
			}
			if len(list.Rows) != c.rows || list.Total == nil || list.Total.More != c.more {
				t.Fatalf("%s: %d rows, total %+v", what, len(list.Rows), list.Total)
			}
		}
		slices.Sort(took)
		t.Logf("a page of twenty conditions, %s: median %v, slowest %v", what, took[2], took[4])
		if took[4] > 5*time.Second {
			t.Errorf("%s: slowest page %v", what, took[4])
		}
	}
}
