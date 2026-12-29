package records_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// counted is an application with five notes, ranked 0 to 4, and how many
// times a count has been read from its database.
func counted(t *testing.T, with ...laraveltest.Option) (context.Context, func() int) {
	t.Helper()

	var counts atomic.Int64
	options := testapp.Options(nil)
	options.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
		if strings.Contains(q.SQL, "count(") {
			counts.Add(1)
		}
	}
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}),
		laraveltest.RefreshDatabase,
	}, with...)
	ctx := laraveltest.New(t, options, with...).Context()
	for i := range 5 {
		stored(t, ctx, &testapp.Note{Title: "note", Rank: int64(i)})
	}
	// The migrations count too.
	before := counts.Load()

	return ctx, func() int { return int(counts.Load() - before) }
}

func notes(total records.Counting) records.Query {
	return records.Query{
		Scope: records.Everything, Columns: []string{"title"}, Sort: "id", Key: "id",
		Page: pagination.Page{Number: 1, Size: 2}, Total: total,
	}
}

// ranked is the notes a condition on their rank keeps.
func rankedFrom(operator string, value any) records.Scope {
	return func(q any) any {
		return q.(*model.Builder[testapp.Note]).Where("rank", operator, value)
	}
}

func count(t *testing.T, ctx context.Context, source records.Source, q records.Query) records.Counted {
	t.Helper()

	got, err := source.Count(ctx, q)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func paged(t *testing.T, ctx context.Context, source records.Source, q records.Query) records.Page {
	t.Helper()

	page, err := source.List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}

	return page
}

func TestACappedCountStopsAtTenThousand(t *testing.T) {
	t.Parallel()

	ctx, _ := counted(t)
	source := records.Of[testapp.Note]()
	if records.MostCounted != 10_000 {
		t.Errorf("MostCounted is %d", records.MostCounted)
	}

	q := notes(records.Capped)
	for _, tt := range []struct {
		most int
		want records.Counted
	}{{3, records.Counted{N: 3, More: true}}, {5, records.Counted{N: 5}}, {0, records.Counted{N: 5}}} {
		q.Most = tt.most
		if got := count(t, ctx, source, q); got != tt.want {
			t.Errorf("counting with at most %d: %+v, want %+v", tt.most, got, tt.want)
		}
		if page := paged(t, ctx, source, q); page.Total == nil || *page.Total != tt.want {
			t.Errorf("a list with at most %d: %+v, want %+v", tt.most, page.Total, tt.want)
		}
		matching := notes(records.Exact)
		matching.Most = tt.most
		if got, err := source.Matching(ctx, matching); err != nil || got != tt.want {
			t.Errorf("matching with at most %d: %+v, %v", tt.most, got, err)
		}
	}

	// The pages go on past what is counted.
	q.Most = 3
	for number, more := range map[int]bool{1: true, 2: true, 3: false} {
		q.Page.Number = number
		if page := paged(t, ctx, source, q); page.More != more || len(page.Records) == 0 {
			t.Errorf("page %d: %d records, more %v", number, len(page.Records), page.More)
		}
	}
}

// A joined scope reads two columns of one name, which a count of a limited
// query would trip over.
func TestACappedCountOfAJoinedScope(t *testing.T) {
	t.Parallel()

	ctx, _ := counted(t)
	joined := func(q any) any {
		return q.(*model.Builder[testapp.Note]).Join("notes as twin", "notes.title", "=", "twin.title")
	}
	twins := func(q any) any {
		return q.(*model.Builder[testapp.Note]).Join("notes as twin", "notes.title", "=", "twin.title").Distinct()
	}
	grouped := func(q any) any {
		return q.(*model.Builder[testapp.Note]).Join("notes as twin", "notes.title", "=", "twin.title").GroupBy("notes.id")
	}
	union := func(q any) any {
		return q.(*model.Builder[testapp.Note]).Where("rank", "<", 2).
			Union(model.Query[testapp.Note]().Where("rank", ">", 3))
	}

	for what, tt := range map[string]struct {
		scope records.Scope
		want  int
	}{"a join": {joined, 25}, "a distinct": {twins, 5}, "a group": {grouped, 5}, "a union": {union, 3}} {
		for _, total := range []records.Counting{records.Exact, records.Capped, records.Cached} {
			q := notes(total)
			q.Scope = tt.scope
			if got := count(t, ctx, records.Of[testapp.Note](), q); got != (records.Counted{N: tt.want}) {
				t.Errorf("%s, counting %d: %+v, want %d", what, total, got, tt.want)
			}
		}
	}
}

func TestNoTotalCountsNothing(t *testing.T) {
	t.Parallel()

	ctx, counts := counted(t)
	page := paged(t, ctx, records.Of[testapp.Note](), notes(records.None))

	if page.Total != nil || !page.More || counts() != 0 {
		t.Errorf("total %+v, more %v, %d counts", page.Total, page.More, counts())
	}
}

func TestACachedCountRunsOnce(t *testing.T) {
	t.Parallel()

	ctx, counts := counted(t)
	source := records.Of[testapp.Note]()
	q := notes(records.Cached)

	for range 3 {
		if got := count(t, ctx, source, q); got != (records.Counted{N: 5}) {
			t.Errorf("got %+v", got)
		}
		page := paged(t, ctx, source, q)
		if page.Total == nil || page.Total.N != 5 || !page.More || len(page.Records) != 2 {
			t.Errorf("got %+v with %d records", page.Total, len(page.Records))
		}
	}
	if counts() != 1 {
		t.Errorf("counted %d times", counts())
	}

	// Matching is what a run is confirmed against.
	for range 2 {
		if _, err := source.Matching(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if counts() != 3 {
		t.Errorf("matching was cached: %d counts", counts())
	}
}

func TestAWriteStartsTheCountAfresh(t *testing.T) {
	t.Parallel()

	ctx, counts := counted(t)
	source := records.Of[testapp.Note]().Kept("deleted_at")
	q := notes(records.Cached)
	q.Scope = rankedFrom(">=", 1)

	want := func(n int, after string) {
		t.Helper()

		if got := count(t, ctx, source, q); got.N != n {
			t.Errorf("after %s: %d, want %d", after, got.N, n)
		}
	}
	want(4, "nothing")

	created := testapp.Note{Title: "note", Rank: 9}
	if err := source.Create(ctx, &created, nil); err != nil {
		t.Fatal(err)
	}
	want(5, "a create")

	if err := source.Update(ctx, &created, db.Values{"rank": 0}); err != nil {
		t.Fatal(err)
	}
	want(4, "an edit")

	ranked, err := model.Query[testapp.Note]().WhereEq("rank", 2).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	two, err := source.Find(ctx, records.Everything, strconv.FormatInt(ranked.ID, 10), false)
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx)
	if err := source.SetDeleted(ctx, two, &now); err != nil {
		t.Fatal(err)
	}
	want(3, "a move to the trash")

	if err := source.SetDeleted(ctx, two, nil); err != nil {
		t.Fatal(err)
	}
	want(4, "a restore")

	if err := source.Delete(ctx, two); err != nil {
		t.Fatal(err)
	}
	want(3, "a delete")

	// An action writes as it likes, and says so.
	stored(t, ctx, &testapp.Note{Title: "note", Rank: 7})
	want(3, "a write from outside")
	source.Changed(ctx)
	want(4, "an action")

	before := counts()
	rolledBack := errors.New("rolled back")
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := source.Create(ctx, &testapp.Note{Title: "note", Rank: 8}, nil); err != nil {
			return err
		}

		return rolledBack
	})
	if !errors.Is(err, rolledBack) {
		t.Fatal(err)
	}
	want(4, "a write rolled back")
	if counts() != before {
		t.Errorf("a write rolled back started the count afresh")
	}
}

func TestTwoScopesNeverShareACount(t *testing.T) {
	t.Parallel()

	ctx, counts := counted(t)
	source := records.Of[testapp.Note]()
	q := notes(records.Cached)

	for from, want := range []int{5, 4, 3} {
		q.Scope = rankedFrom(">=", from)
		if got := count(t, ctx, source, q); got.N != want {
			t.Errorf("from %d: %d, want %d", from, got.N, want)
		}
	}
	if counts() != 3 {
		t.Errorf("counted %d times", counts())
	}
}

func TestValuesOfDifferentTypesNeverShareACount(t *testing.T) {
	t.Parallel()

	ctx, counts := counted(t)
	source := records.Of[testapp.Note]()
	q := notes(records.Cached)

	for _, value := range []any{int64(1), "1"} {
		q.Scope = rankedFrom("=", value)
		if got := count(t, ctx, source, q); got.N != 1 {
			t.Errorf("%T: %d", value, got.N)
		}
	}
	if counts() != 2 {
		t.Errorf("a number and its text shared a count: %d counts", counts())
	}

	// A pointer is what it points at, not where.
	rank := int64(4)
	q.Scope = rankedFrom(">=", &rank)
	if got := count(t, ctx, source, q); got.N != 1 {
		t.Errorf("from 4: %d", got.N)
	}
	rank = 3
	if got := count(t, ctx, source, q); got.N != 2 {
		t.Errorf("from 3, by the same pointer: %d", got.N)
	}
}

// Review focus 5: a scope that uses the present time is another statement each
// time.
func TestAScopeThatChangesWithTimeIsCountedEachTime(t *testing.T) {
	t.Parallel()

	ctx, counts := counted(t)
	q := notes(records.Cached)
	for range 3 {
		q.Scope = func(q any) any {
			return q.(*model.Builder[testapp.Note]).Where("rank", ">=", 0).
				WhereNull("deleted_at").Where("created_at", "<=", date.Now(ctx))
		}
		count(t, ctx, records.Of[testapp.Note](), q)
		time.Sleep(2 * time.Millisecond)
	}

	if counts() != 3 {
		t.Errorf("counted %d times", counts())
	}
}

// One application may read the same statement from several databases, one for
// each tenant, say.
func TestTwoDatabasesNeverShareACount(t *testing.T) {
	t.Parallel()

	ctx, _ := counted(t)
	other, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "tenant.db")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() }) // The file goes with the test.
	tenant := other.Context(ctx)
	_, err = db.Unprepared(tenant, `create table notes (id integer primary key, title text, rank integer, deleted_at datetime, created_at datetime, updated_at datetime)`)
	if err != nil {
		t.Fatal(err)
	}

	source, q := records.Of[testapp.Note](), notes(records.Cached)
	if got := count(t, ctx, source, q); got.N != 5 {
		t.Errorf("here: %d", got.N)
	}
	if got := count(t, tenant, source, q); got.N != 0 {
		t.Errorf("in another database: %d", got.N)
	}
}

func TestABrokenCacheStillCounts(t *testing.T) {
	t.Parallel()

	var reported atomic.Int64
	var counts atomic.Int64
	options := testapp.Options(nil)
	options.Errors = web.Errors{Report: func(context.Context, error) { reported.Add(1) }}
	options.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
		if strings.Contains(q.SQL, "count(") {
			counts.Add(1)
		}
	}
	ctx := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"DATABASE_URL": testapp.DatabaseURL(), "CACHE_STORE": "redis", "REDIS_URL": "redis://127.0.0.1:1",
	}), laraveltest.RefreshDatabase).Context()
	source := records.Of[testapp.Note]()
	q := notes(records.Cached)
	before := counts.Load()

	// A write is not refused because the cache is down.
	if err := source.Create(ctx, &testapp.Note{Title: "note"}, nil); err != nil {
		t.Fatal(err)
	}
	if reported.Load() != 1 {
		t.Errorf("a write reported %d times", reported.Load())
	}
	for range 2 {
		if got := count(t, ctx, source, q); got.N != 1 {
			t.Errorf("got %d", got.N)
		}
	}
	if counts.Load()-before != 2 || reported.Load() != 3 {
		t.Errorf("%d counts, %d reports", counts.Load()-before, reported.Load())
	}
}

func TestCachedTotalsAreReadOnce(t *testing.T) {
	t.Parallel()

	var reads atomic.Int64
	options := testapp.Options(nil)
	options.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
		if strings.Contains(q.SQL, "sum(") || strings.Contains(q.SQL, "max(") {
			reads.Add(1)
		}
	}
	ctx := laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase).Context()
	// Zeros are values, not gaps.
	free, apple := priced("free", 0, 0, "EUR"), priced("apple", 3, 250, "EUR")
	weightless, weighed := numeric.MustParse("0"), numeric.MustParse("1.25")
	released := date.Today(ctx)
	free.Weight, apple.Weight, apple.ReleasedOn = &weightless, &weighed, &released
	stored(t, ctx, free, apple, priced("pear", 5, 400, "USD"))
	measures := []records.Measure{
		{Column: "stock", Of: everyMeasure},
		{Column: "weight", Of: everyMeasure},
		{Column: "released_on", Of: []string{"min", "max", "count"}},
		{Column: "created_at", Of: []string{"min", "max", "count"}},
		{Column: "price_amount", Unit: "price_currency", Of: everyMeasure},
	}
	q := records.Query{Scope: records.Everything, Total: records.Cached}

	first := totals[testapp.Product](t, ctx, q, measures...)
	read := reads.Load()
	second := totals[testapp.Product](t, ctx, q, measures...)

	if reads.Load() != read {
		t.Errorf("read again: %d, then %d", read, reads.Load())
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("what was kept differs:\n%+v\n%+v", first, second)
	}
	// Other columns are other totals.
	other := totals[testapp.Product](t, ctx, q, measures[0])
	if len(other.Plain) != 1 || len(other.Grouped) != 0 {
		t.Errorf("got %+v", other)
	}
}

// NULL and "" are different values, and so are their counts.
func TestNullAndEmptyNeverShareACount(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for range 3 {
		stored(t, ctx, &testapp.Note{Title: "", Rank: 1})
	}
	q := cursored("rank", "id", false)
	q.Total = records.Cached
	of := func(title sql.NullString) int {
		t.Helper()

		q.Scope = func(q any) any { return q.(*model.Builder[testapp.Note]).Where("title", "=", title) }

		return paged(t, ctx, records.Of[testapp.Note](), q).Total.N
	}

	if got := of(sql.NullString{Valid: true}); got != 3 {
		t.Errorf("empty: counted %d", got)
	}
	if got := of(sql.NullString{}); got != 0 {
		t.Errorf("NULL: counted %d", got)
	}
}

// A scope can reach into another table, as a membership does.
func TestAWriteToAnotherTableStartsCountsAfresh(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	stored(t, ctx, &testapp.Note{Title: "a", Rank: 1})
	q := cursored("rank", "id", false)
	q.Total = records.Cached
	q.Scope = func(q any) any {
		return q.(*model.Builder[testapp.Note]).WhereRaw("title in (select name from tags)")
	}
	if got := paged(t, ctx, records.Of[testapp.Note](), q).Total.N; got != 0 {
		t.Fatalf("counted %d", got)
	}
	if err := records.Of[testapp.Tag]().Create(ctx, &testapp.Tag{Name: "a"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := paged(t, ctx, records.Of[testapp.Note](), q).Total.N; got != 1 {
		t.Errorf("after the write: counted %d", got)
	}
}
