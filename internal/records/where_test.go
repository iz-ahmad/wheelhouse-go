package records_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func leaf(test records.Test) records.Where { return records.Where{Test: &test} }

func opposite(test records.Test) records.Where {
	test.Not = !test.Not

	return leaf(test)
}

func allOf(of ...records.Where) records.Where { return records.Where{Of: of} }

func anyOf(of ...records.Where) records.Where { return records.Where{Any: true, Of: of} }

// matched is the names of what the expression keeps, sorted, after checking
// that the list and its count agree.
func matched[T any](t *testing.T, ctx context.Context, source records.Source, scope records.Scope, column string, name func(*T) string, where records.Where) []string {
	t.Helper()

	q := records.Query{Scope: scope, Where: &where, Columns: []string{column}, Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 100}}
	page, err := source.List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, record := range page.Records {
		names = append(names, name(record.(*T)))
	}
	slices.Sort(names)
	counted, err := source.Matching(ctx, q)
	if err != nil || counted.N != len(names) {
		t.Fatalf("counted %+v, listed %v: %v", counted, names, err)
	}

	return names
}

func productNames(t *testing.T, ctx context.Context, where records.Where) []string {
	t.Helper()

	return matched(t, ctx, records.Of[testapp.Product](), records.Everything, "name",
		func(p *testapp.Product) string { return p.Name }, where)
}

func categoryNames(t *testing.T, ctx context.Context, scope records.Scope, where records.Where) []string {
	t.Helper()

	return matched(t, ctx, records.Of[testapp.Category](), scope, "name",
		func(c *testapp.Category) string { return c.Name }, where)
}

func made[T any](t *testing.T, ctx context.Context, all ...*T) {
	t.Helper()

	for _, record := range all {
		if err := model.Create(ctx, record); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnExpressionStaysInsideTheScope(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	made(t, ctx,
		&testapp.Category{TeamID: 1, Name: "alpha"}, &testapp.Category{TeamID: 1, Name: "bench"},
		&testapp.Category{TeamID: 2, Name: "gamma"}, &testapp.Category{TeamID: 2, Name: "delta"})
	// Whatever a row's name or key, one of the two keeps it.
	everything := anyOf(
		leaf(records.Test{Text: "a", Like: records.Contains, Match: records.Match{Column: "name"}}),
		leaf(records.Test{Match: records.Match{Column: "id", From: int64(0), To: int64(1_000_000_000)}}),
	)

	for name, tt := range map[string]struct {
		scope narrowing
		want  []string
	}{
		"a condition": {func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereEq("team_id", 1)
		}, []string{"alpha", "bench"}},
		"an or": {func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereEq("team_id", 1).OrWhereEq("name", "delta")
		}, []string{"alpha", "bench", "delta"}},
		"a union": {both("name", "alpha", "gamma"), []string{"alpha", "gamma"}},
		"a joined": {func(q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.Join("categories as twins", "twins.id", "=", "categories.id").Where("twins.team_id", "=", 1)
		}, []string{"alpha", "bench"}},
	} {
		if got := categoryNames(t, ctx, narrow(tt.scope), everything); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestOppositesKeepTheEmptyOnes(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	chairs := &testapp.Category{TeamID: 1, Name: "chairs"}
	made(t, ctx, chairs)
	light, heavy := numeric.MustParse("1.5"), numeric.MustParse("20")
	text, blank := "a chair", ""
	euro := testapp.Money{Currency: "EUR"}
	made(t, ctx,
		&testapp.Product{Name: "full", Description: &text, Weight: &light, CategoryID: &chairs.ID, Price: euro},
		&testapp.Product{Name: "blank", Description: &blank, Weight: &heavy, Price: euro},
		&testapp.Product{Name: "none", Price: euro})
	every := []string{"blank", "full", "none"}

	for name, tt := range map[string]struct {
		test records.Test
		want []string
	}{
		"contains":  {records.Test{Text: "chair", Like: records.Contains, Match: records.Match{Column: "description"}}, []string{"full"}},
		"is":        {records.Test{Text: "a chair", Like: records.Same, Match: records.Match{Column: "description"}}, []string{"full"}},
		"any of":    {records.Test{Match: records.Match{Column: "category_id", In: []any{chairs.ID}}}, []string{"full"}},
		"a range":   {records.Test{Match: records.Match{Column: "weight", From: numeric.MustParse("1"), To: numeric.MustParse("2")}}, []string{"full"}},
		"from":      {records.Test{Match: records.Match{Column: "weight", From: numeric.MustParse("2")}}, []string{"blank"}},
		"empty":     {records.Test{Null: true, Textual: true, Match: records.Match{Column: "description"}}, []string{"blank", "none"}},
		"no number": {records.Test{Null: true, Match: records.Match{Column: "weight"}}, []string{"none"}},
		"filled": {records.Test{Match: records.Match{Column: "category_id"}, Held: &records.Held{
			By: records.Of[testapp.Category](), Scope: records.Everything, ForeignKey: "id", AtLeast: 1,
		}}, []string{"full"}},
	} {
		if got := productNames(t, ctx, leaf(tt.test)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
		var rest []string
		for _, product := range every {
			if !slices.Contains(tt.want, product) {
				rest = append(rest, product)
			}
		}
		if got := productNames(t, ctx, opposite(tt.test)); !slices.Equal(got, rest) {
			t.Errorf("not %s: got %v, want %v", name, got, rest)
		}
	}
}

func TestAMomentBeforeHasAnOpposite(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	at := func(day int) *time.Time { moment := time.Date(2026, 3, day, 12, 0, 0, 0, time.UTC); return &moment }
	made(t, ctx,
		&testapp.Meeting{Name: "first", StartsAt: at(1)}, &testapp.Meeting{Name: "second", StartsAt: at(2)},
		&testapp.Meeting{Name: "third", StartsAt: at(3)}, &testapp.Meeting{Name: "never"})
	test := records.Test{Match: records.Match{Column: "starts_at", From: *at(2), Before: *at(3)}}
	names := func(where records.Where) []string {
		return matched(t, ctx, records.Of[testapp.Meeting](), records.Everything, "name",
			func(m *testapp.Meeting) string { return m.Name }, where)
	}

	if got := names(leaf(test)); !slices.Equal(got, []string{"second"}) {
		t.Errorf("got %v", got)
	}
	if got := names(opposite(test)); !slices.Equal(got, []string{"first", "never", "third"}) {
		t.Errorf("got %v", got)
	}
}

func TestTextIsMatchedAsWritten(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	for _, name := range []string{"100%", "1000", "a_b", "axb", `c\d`, "cd", "!x", "yx", "it's", "Chair"} {
		made(t, ctx, &testapp.Category{Name: name})
	}

	for _, tt := range []struct {
		text string
		like records.Like
		want []string
	}{
		{"100%", records.Contains, []string{"100%"}},
		{"0%", records.Ends, []string{"100%"}},
		{"a_b", records.Contains, []string{"a_b"}},
		{"a_", records.Starts, []string{"a_b"}},
		{`c\d`, records.Same, []string{`c\d`}},
		{`\`, records.Contains, []string{`c\d`}},
		{"!", records.Starts, []string{"!x"}},
		{"'", records.Contains, []string{"it's"}},
		{"CHAIR", records.Same, []string{"Chair"}},
		{"hai", records.Contains, []string{"Chair"}},
		{"hai", records.Starts, nil},
		{"x", records.Ends, []string{"!x", "yx"}},
	} {
		where := leaf(records.Test{Text: tt.text, Like: tt.like, Match: records.Match{Column: "name"}})
		if got := categoryNames(t, ctx, records.Everything, where); !slices.Equal(got, tt.want) {
			t.Errorf("%s %q: got %q, want %q", tt.like, tt.text, got, tt.want)
		}
	}
}

func TestCountingRelatedRecords(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	folders := []*testapp.Folder{{Name: "none"}, {Name: "one"}, {Name: "two"}, {Name: "thrown"}}
	made(t, ctx, folders...)
	gone := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	made(t, ctx,
		&testapp.Note{Title: "a", FolderID: &folders[1].ID},
		&testapp.Note{Title: "b", FolderID: &folders[2].ID},
		&testapp.Note{Title: "c", FolderID: &folders[2].ID},
		&testapp.Note{Title: "d", FolderID: &folders[3].ID},
		&testapp.Note{Title: "e", FolderID: &folders[3].ID, DeletedAt: &gone},
		&testapp.Note{Title: "loose"})
	notes := records.Of[testapp.Note]().Kept("deleted_at")
	held := func(scope records.Scope, atLeast int, atMost *int) records.Test {
		return records.Test{Match: records.Match{Column: "id"}, Held: &records.Held{
			By: notes, Scope: scope, ForeignKey: "folder_id", AtLeast: atLeast, AtMost: atMost,
		}}
	}
	names := func(where records.Where) []string {
		return matched(t, ctx, records.Of[testapp.Folder](), records.Everything, "name",
			func(f *testapp.Folder) string { return f.Name }, where)
	}
	of := func(title string) *model.Builder[testapp.Note] {
		return model.Query[testapp.Note]().WhereEq("title", title)
	}
	union := func(q any) any {
		return q.(*model.Builder[testapp.Note]).WhereEq("title", "b").Union(of("c"))
	}

	for name, tt := range map[string]struct {
		where records.Where
		want  []string
	}{
		"none":                  {leaf(held(records.Everything, 0, new(0))), []string{"none"}},
		"exactly one":           {leaf(held(records.Everything, 1, new(1))), []string{"one", "thrown"}},
		"at least two":          {leaf(held(records.Everything, 2, nil)), []string{"two"}},
		"at most one":           {leaf(held(records.Everything, 0, new(1))), []string{"none", "one", "thrown"}},
		"any number":            {leaf(held(records.Everything, 0, nil)), []string{"none", "one", "thrown", "two"}},
		"any number, or a name": {anyOf(leaf(held(records.Everything, 0, nil)), leaf(records.Test{Text: "one", Like: records.Same, Match: records.Match{Column: "name"}})), []string{"none", "one", "thrown", "two"}},
		"the opposite of one":   {opposite(held(records.Everything, 1, new(1))), []string{"none", "two"}},
		"within a union":        {leaf(held(union, 2, nil)), []string{"two"}},
		"outside a union":       {leaf(held(union, 0, new(0))), []string{"none", "one", "thrown"}},
	} {
		if got := names(tt.where); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

// A scope that joins can list a record more than once, which mustn't count it
// more than once.
func TestARecordIsCountedOnce(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	folder := &testapp.Folder{Name: "one"}
	made(t, ctx, folder, &testapp.Folder{Name: "other"}, &testapp.Folder{Name: "third"})
	made(t, ctx, &testapp.Note{Title: "a", FolderID: &folder.ID})
	joined := func(q any) any {
		return q.(*model.Builder[testapp.Note]).Join("folders", "folders.id", ">", "notes.rank")
	}
	where := leaf(records.Test{Match: records.Match{Column: "id"}, Held: &records.Held{
		By: records.Of[testapp.Note](), Scope: joined, ForeignKey: "folder_id", AtLeast: 2,
	}})

	got := matched(t, ctx, records.Of[testapp.Folder](), records.Everything, "name",
		func(f *testapp.Folder) string { return f.Name }, where)
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestGroupsNest(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	euro := testapp.Money{Currency: "EUR"}
	for name, stock := range map[string]int64{"a": 1, "b": 5, "c": 10} {
		made(t, ctx, &testapp.Product{Name: name, Stock: stock, Price: euro})
	}
	name := func(is string) records.Where {
		return leaf(records.Test{Text: is, Like: records.Same, Match: records.Match{Column: "name"}})
	}
	atLeast := func(stock int64) records.Where {
		return leaf(records.Test{Match: records.Match{Column: "stock", From: stock}})
	}

	for what, tt := range map[string]struct {
		where records.Where
		want  []string
	}{
		"all":            {allOf(name("a"), atLeast(5)), nil},
		"any":            {anyOf(name("a"), atLeast(5)), []string{"a", "b", "c"}},
		"all of an any":  {allOf(anyOf(name("a"), name("b")), atLeast(5)), []string{"b"}},
		"any of an all":  {anyOf(name("a"), allOf(name("c"), atLeast(5))), []string{"a", "c"}},
		"three levels":   {allOf(atLeast(1), anyOf(name("a"), allOf(name("b"), atLeast(5)))), []string{"a", "b"}},
		"an empty group": {allOf(), nil},
		"inside another": {anyOf(name("a"), allOf()), []string{"a"}},
	} {
		if got := productNames(t, ctx, tt.where); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", what, got, tt.want)
		}
	}
}
