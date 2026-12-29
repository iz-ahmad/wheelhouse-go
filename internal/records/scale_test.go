package records_test

import (
	"context"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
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
	middle, err := pagination.ParseCursor(first.Next)
	if err != nil {
		t.Fatal(err)
	}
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
	measured("by cursor, after 500,000 rows", cursors, page(1, middle.String()), million/2-1)
	for number := 1; number <= 10; number++ {
		measured("numbered page "+strconv.Itoa(number), numbers, page(number, ""), million-25*(number-1))
	}
}
