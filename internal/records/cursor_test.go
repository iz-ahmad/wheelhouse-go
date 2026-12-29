package records_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// cursored is a list by cursor, three to a page.
func cursored(sort, key string, desc bool) records.Query {
	return records.Query{
		Scope: records.Everything, Columns: []string{sort}, Sort: sort, Key: key, Desc: desc,
		Page: pagination.Page{Number: 1, Size: 3}, Total: records.None, Cursors: true,
	}
}

// ids are the keys of a page, as text.
func ids(page records.Page) []string {
	out := []string{}
	for _, record := range page.Records {
		out = append(out, fmt.Sprint(reflect.ValueOf(record).Elem().FieldByName("ID").Interface()))
	}

	return out
}

// walked reads a list to its end and back, and checks that both ways hold what
// numbered pages do, in the same order.
func walked(t *testing.T, ctx context.Context, source records.Source, q records.Query, what string) {
	t.Helper()

	all := q
	all.Cursors, all.Page = false, pagination.Page{Number: 1, Size: 100}
	want := ids(paged(t, ctx, source, all))

	var forward, last []string
	page := paged(t, ctx, source, q)
	if page.Previous != "" {
		t.Errorf("%s: the first page has one before it", what)
	}
	for range 50 {
		last = ids(page)
		forward = append(forward, last...)
		if page.Next == "" {
			break
		}
		if !page.More {
			t.Errorf("%s: a next page, and no more", what)
		}
		q.Cursor = page.Next
		page = paged(t, ctx, source, q)
	}
	if !slices.Equal(forward, want) {
		t.Errorf("%s: forward %v, want %v", what, forward, want)
	}

	back := slices.Clone(last)
	for range 50 {
		if page.Previous == "" {
			break
		}
		q.Cursor = page.Previous
		page = paged(t, ctx, source, q)
		if page.Next == "" {
			t.Errorf("%s: a page read back has none after it", what)
		}
		back = append(ids(page), back...)
	}
	if !slices.Equal(back, want) {
		t.Errorf("%s: back %v, want %v", what, back, want)
	}
}

func TestCursorPagesHoldEveryRowOnce(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	morning := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	for i := range 11 {
		at := morning.Add(time.Duration(i/4) * time.Hour)
		stored(t, ctx, &testapp.Note{Title: []string{"b", "a", "c"}[i%3], Rank: int64(i % 4), CreatedAt: at})
		stored(t, ctx, priced("p", 1, int64(100*(i%3)), "EUR"))
		stored(t, ctx, &testapp.Sample{
			Day: date.Of(morning.AddDate(0, 0, i%3)), Amount: numeric.MustParse([]string{"0.10", "2.50", "10.00", "-1.25"}[i%4]), TakenAt: at,
		})
		stored(t, ctx, &testapp.Device{Name: "d"})
	}

	for _, desc := range []bool{false, true} {
		for _, column := range []string{"rank", "title", "created_at", "id"} {
			walked(t, ctx, records.Of[testapp.Note](), cursored(column, "id", desc), fmt.Sprintf("notes by %s, desc %v", column, desc))
		}
		walked(t, ctx, records.Of[testapp.Product](), cursored("price_amount", "id", desc), fmt.Sprintf("money, desc %v", desc))
		for what, scope := range map[string]records.Scope{
			"a joined": func(q any) any {
				return q.(*model.Builder[testapp.Note]).Join("notes as twin", "notes.title", "=", "twin.title").Distinct()
			},
			"a union": func(q any) any {
				return q.(*model.Builder[testapp.Note]).Where("rank", "<", 2).
					Union(model.Query[testapp.Note]().Where("rank", ">", 2))
			},
		} {
			scoped := cursored("rank", "id", desc)
			scoped.Scope = scope
			walked(t, ctx, records.Of[testapp.Note](), scoped, fmt.Sprintf("%s scope, desc %v", what, desc))
		}
		for _, column := range []string{"day", "amount", "taken_at"} {
			walked(t, ctx, records.Of[testapp.Sample](), cursored(column, "id", desc), fmt.Sprintf("samples by %s, desc %v", column, desc))
		}
		walked(t, ctx, records.Of[testapp.Device](), cursored("id", "id", desc), fmt.Sprintf("uuids, desc %v", desc))
	}
}

// A sort value too long for an address, or with a zero byte, still leads on.
func TestCursorPagesGoOnPastValuesAnAddressCantHold(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	long := strings.Repeat("ব", 1500)
	tails := []string{long, long, long}
	switch db.From(ctx).Dialect() {
	case db.SQLite: // and it alone takes text that isn't UTF-8
		tails = []string{long, "a\x00b", "c\xff"}
	case db.MySQL, db.MariaDB:
		tails = []string{long, "a\x00b", long}
	}
	for i := range 11 {
		stored(t, ctx, &testapp.Sample{Day: date.Of(date.Now(ctx)), TakenAt: date.Now(ctx), Memo: []string{"b", "a", "c"}[i%3] + tails[i%3]})
	}
	source := records.Of[testapp.Sample]()
	for _, desc := range []bool{false, true} {
		walked(t, ctx, source, cursored("memo", "id", desc), fmt.Sprintf("long values, desc %v", desc))
	}

	q := cursored("memo", "id", false)
	first := paged(t, ctx, source, q)
	if len(first.Next) > 2000 {
		t.Fatalf("a cursor of %d characters", len(first.Next))
	}
	// The row the cursor names must still be there, and in scope.
	for what, scope := range map[string]records.Scope{
		"out of scope": func(q any) any { return q.(*model.Builder[testapp.Sample]).Where("id", "<", 0) },
		"in scope":     records.Everything,
	} {
		scoped := q
		scoped.Scope, scoped.Cursor = scope, first.Next
		page := paged(t, ctx, source, scoped)
		if (what == "in scope") != (page.Previous != "") {
			t.Errorf("%s: previous %q", what, page.Previous)
		}
	}
	for _, key := range []string{"999999", "abc", "-1", "1.5", "99999999999999999999"} {
		q.Cursor = sealed(t, ctx, encoded(`{"_order":"memo","_pointsToNextItems":true,"_row":"`+key+`"}`))
		if page := paged(t, ctx, source, q); !slices.Equal(ids(page), ids(first)) {
			t.Errorf("row %s: got %v", key, ids(page))
		}
	}
}

// The framework's own cursor writes such a number as its word, which it then
// refuses.
func TestCursorPagesSortANumberWrittenAsAWord(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for i := range 11 {
		stored(t, ctx, &testapp.Sample{Day: date.Of(date.Now(ctx)), TakenAt: date.Now(ctx), Level: testapp.Level(i % 3)})
	}
	for _, desc := range []bool{false, true} {
		walked(t, ctx, records.Of[testapp.Sample](), cursored("level", "id", desc), fmt.Sprintf("level, desc %v", desc))
	}
}

// sealed is a cursor as the panel would send it, holding any text.
func sealed(t *testing.T, ctx context.Context, cursor string) string {
	t.Helper()

	text, err := crypt.EncryptString(ctx, cursor)
	if err != nil {
		t.Fatal(err)
	}

	return text
}

// opened is what a cursor the panel sent holds.
func opened(t *testing.T, ctx context.Context, cursor string) pagination.Cursor {
	t.Helper()

	text, err := crypt.DecryptString(ctx, cursor)
	if err != nil {
		t.Fatal(err)
	}
	held, err := pagination.ParseCursor(text)
	if err != nil {
		t.Fatal(err)
	}

	return held
}

// A database can fail on a value the Go type allows, such as a number too wide
// for its column, so no value from a request is ever bound.
func TestOnlyACursorThePanelWroteIsRead(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for range 5 {
		stored(t, ctx, &testapp.Sample{Day: date.Of(date.Now(ctx)), TakenAt: date.Now(ctx)})
	}
	source := records.Of[testapp.Sample]()
	q := cursored("level", "id", false)
	first := paged(t, ctx, source, q)
	issued := opened(t, ctx, first.Next)

	tampered := []byte(first.Next)
	tampered[len(tampered)/2] ^= 1
	cursors := map[string]string{"its own text": issued.String(), "one changed": string(tampered)}
	for _, value := range []any{int64(1<<63 - 1), []byte{0xff, 0}, time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC), "a\x00"} {
		issued.Values["samples.level"] = value
		cursors[fmt.Sprintf("%#v", value)] = issued.String()
	}
	for what, cursor := range cursors {
		q.Cursor = cursor
		page, err := source.List(ctx, q)
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		if !slices.Equal(ids(page), ids(first)) || page.Previous != "" {
			t.Errorf("%s: got %v, want %v", what, ids(page), ids(first))
		}
	}
}

// ranks stores a note of each rank and names them by it.
func ranks(t *testing.T, ctx context.Context, of ...int64) map[string]int64 {
	t.Helper()

	named := map[string]int64{}
	for _, rank := range of {
		n := testapp.Note{Title: "n", Rank: rank}
		stored(t, ctx, &n)
		named[fmt.Sprint(n.ID)] = rank
	}

	return named
}

func ranksOf(named map[string]int64, page records.Page) []int64 {
	out := []int64{}
	for _, id := range ids(page) {
		out = append(out, named[id])
	}

	return out
}

// Review focus 4: rows that come and go don't show one twice or skip one.
func TestRowsThatComeAndGoBetweenPages(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	named := ranks(t, ctx, 10, 20, 30, 40, 50, 60, 70)
	source, q := records.Of[testapp.Note](), cursored("rank", "id", false)

	first := paged(t, ctx, source, q)
	// The last row of the page goes, a row comes before it and one after.
	if _, err := db.Table("notes").WhereEq("rank", 30).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	for id, rank := range ranks(t, ctx, 15, 45) {
		named[id] = rank
	}

	q.Cursor = first.Next
	second := paged(t, ctx, source, q)
	if got := ranksOf(named, second); !slices.Equal(got, []int64{40, 45, 50}) {
		t.Errorf("after it: %v", got)
	}
	q.Cursor = second.Previous
	if got := ranksOf(named, paged(t, ctx, source, q)); !slices.Equal(got, []int64{10, 15, 20}) {
		t.Errorf("back before it: %v", got)
	}
}

func TestACursorOfAnotherSortStartsOver(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ranks(t, ctx, 1, 2, 3, 4, 5, 6, 7)
	source := records.Of[testapp.Note]()
	next := paged(t, ctx, source, cursored("rank", "id", false)).Next

	for what, q := range map[string]records.Query{
		"another column":    cursored("title", "id", false),
		"the other way":     cursored("rank", "id", true),
		"another by itself": cursored("id", "id", false),
	} {
		first := ids(paged(t, ctx, source, q))
		q.Cursor = next
		page := paged(t, ctx, source, q)
		if !slices.Equal(ids(page), first) || page.Previous != "" {
			t.Errorf("%s: got %v, want %v", what, ids(page), first)
		}
	}
}

// encoded is a cursor as the framework writes one, with any JSON.
func encoded(json string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(json))
}

func TestABrokenCursorStartsOver(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ranks(t, ctx, 1, 2, 3, 4, 5, 6, 7)
	source, q := records.Of[testapp.Note](), cursored("rank", "id", false)
	first := paged(t, ctx, source, q)
	whole := opened(t, ctx, first.Next)
	with := func(column string, value any) string {
		changed := pagination.Cursor{Values: map[string]any{}}
		for name, kept := range whole.Values {
			changed.Values[name] = kept
		}
		changed.Values[column] = value

		return sealed(t, ctx, changed.String())
	}

	for what, cursor := range map[string]string{
		"not base64":          "***",
		"not JSON":            sealed(t, ctx, encoded("no")),
		"nothing in it":       sealed(t, ctx, encoded(`{"_pointsToNextItems":true}`)),
		"text for a number":   with("notes.rank", "one"),
		"a number too large":  with("notes.id", uint64(1<<63)),
		"a time for a number": with("notes.rank", date.Now(ctx)),
		"too long":            first.Next + strings.Repeat("A", 2000),
	} {
		q.Cursor = cursor
		page := paged(t, ctx, source, q)
		if !slices.Equal(ids(page), ids(first)) || page.Previous != "" {
			t.Errorf("%s: got %v, want %v", what, ids(page), ids(first))
		}
	}
}

// PostgreSQL holds no zero byte in text, and no cursor from a request is bound.
func TestACursorWithAZeroByteStartsOver(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ranks(t, ctx, 1, 2, 3, 4, 5, 6, 7)
	source, q := records.Of[testapp.Note](), cursored("title", "id", false)
	first := paged(t, ctx, source, q)
	cursor := opened(t, ctx, first.Next)
	cursor.Values["notes.title"] = "n\x00"

	q.Cursor = cursor.String()
	if page := paged(t, ctx, source, q); !slices.Equal(ids(page), ids(first)) || page.Previous != "" {
		t.Errorf("got %v, want %v", ids(page), ids(first))
	}
}

func TestACursorNeverLeavesTheScope(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ranks(t, ctx, 1, 2, 3, 4, 5, 6, 7, 8)
	source, q := records.Of[testapp.Note](), cursored("rank", "id", false)
	next := paged(t, ctx, source, q).Next

	// Another person's: every other rank, some before the cursor.
	q.Scope = func(q any) any { return q.(*model.Builder[testapp.Note]).Where("rank", ">", 5) }
	q.Cursor = next
	page := paged(t, ctx, source, q)
	if len(page.Records) != 3 {
		t.Fatalf("got %d", len(page.Records))
	}
	for _, record := range page.Records {
		if record.(*testapp.Note).Rank <= 5 {
			t.Errorf("outside the scope: %d", record.(*testapp.Note).Rank)
		}
	}
}

func TestCursorPagesCountAsTheListSays(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ranks(t, ctx, 1, 2, 3, 4, 5)
	q := cursored("rank", "id", false)

	for how, want := range map[records.Counting]records.Counted{
		records.Exact: {N: 5}, records.Cached: {N: 5}, records.Capped: {N: 4, More: true},
	} {
		q.Total, q.Most = how, 4
		page := paged(t, ctx, records.Of[testapp.Note](), q)
		if page.Total == nil || *page.Total != want || page.Next == "" {
			t.Errorf("counting %d: %+v", how, page.Total)
		}
	}
}
