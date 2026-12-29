package screens_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

const cantApply = "This advanced filter can't be applied. Change it or clear it."

// filterable lists a product by each kind of field.
func filterable() listing {
	return listing{
		columns: []column.Column{
			column.Text("name").Sortable(), column.Text("description"), column.Text("category.name"), column.Badge("status"),
			column.Number("stock"), column.Decimal("weight"), column.Boolean("active"), column.Date("released_on"),
			column.DateTime("created_at"), column.Money("price"),
		},
		filters: []filter.Filter{filter.NumberRange("price").Currency("EUR"), filter.BelongsTo("category"), filter.Select("status")},
	}
}

// sorted is a product screen with three products: a chair, a lamp and a plain
// one with no value in any column that may be empty.
func sorted(t *testing.T, categories resource.Resource) (app, *screens.Screen, map[string]int64) {
	t.Helper()

	a := start(t)
	ours, theirs := &testapp.Category{TeamID: 1, Name: "Seats"}, &testapp.Category{TeamID: 2, Name: "Lights"}
	create(t, a, ours, theirs)
	light, heavy := numeric.MustParse("1.5"), numeric.MustParse("12")
	early, late := date.Of(time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)), date.Of(time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC))
	wood, blank := "Oak & pine", ""
	create(t, a,
		&testapp.Product{
			Name: "Chair", Description: &wood, Status: testapp.Live, Stock: 4, Weight: &light, Active: true,
			ReleasedOn: &early, CategoryID: &ours.ID, Price: testapp.Money{Amount: 500, Currency: "EUR"},
		},
		&testapp.Product{
			Name: "Lamp", Description: &blank, Status: testapp.Draft, Stock: 9, Weight: &heavy,
			ReleasedOn: &late, CategoryID: &theirs.ID, Price: testapp.Money{Amount: 500, Currency: "USD"},
		},
		&testapp.Product{Name: "Plain", Status: testapp.OutOfStock, Price: testapp.Money{Amount: 9000, Currency: "EUR"}},
	)
	s := build(t, filterable(), categories)[0]

	return a, s, map[string]int64{"Seats": ours.ID, "Lights": theirs.ID}
}

func expressed(t *testing.T, a app, s *screens.Screen, expression string) []string {
	t.Helper()

	return values(list(t, a, s, screens.Request{Where: expression, Sort: "name"}), "name")
}

func one(field, operator string, values ...string) string {
	parts := []string{strconv.Quote(field), strconv.Quote(operator)}
	for _, value := range values {
		parts = append(parts, strconv.Quote(value))
	}

	return `{"all":[[` + strings.Join(parts, ",") + `]]}`
}

func TestReadingAnExpression(t *testing.T) {
	t.Parallel()

	a, s, keys := sorted(t, resource.Of[testapp.Category]())
	seats := strconv.FormatInt(keys["Seats"], 10)
	now := date.Now(a.ctx).UTC()
	all := []string{"Chair", "Lamp", "Plain"}

	for _, tt := range []struct {
		expression string
		want       []string
	}{
		{"", all},
		{one("name", "contains", "AI"), []string{"Chair", "Plain"}},
		{one("name", "lacks", "ai"), []string{"Lamp"}},
		{one("name", "starts", "la"), []string{"Lamp"}},
		{one("name", "ends", "in"), []string{"Plain"}},
		{one("name", "is", "chair"), []string{"Chair"}},
		{one("name", "is_not", "chair"), []string{"Lamp", "Plain"}},
		{one("name", "contains", "  cha\tir "), nil},
		{one("name", "contains", " chair "), []string{"Chair"}},
		{one("description", "contains", "&"), []string{"Chair"}},
		{one("description", "lacks", "oak"), []string{"Lamp", "Plain"}},
		{one("description", "empty"), []string{"Lamp", "Plain"}},
		{one("description", "filled"), []string{"Chair"}},
		{one("status", "any_of", "live", "draft"), []string{"Chair", "Lamp"}},
		{one("status", "none_of", "live"), []string{"Lamp", "Plain"}},
		{one("category", "any_of", seats), []string{"Chair"}},
		{one("category", "none_of", seats), []string{"Lamp", "Plain"}},
		{one("category", "empty"), []string{"Plain"}},
		{one("category", "filled"), []string{"Chair", "Lamp"}},
		{one("stock", "between", "4..4"), []string{"Chair"}},
		{one("stock", "between", "3.5.."), []string{"Chair", "Lamp"}},
		{one("stock", "between", "..3"), []string{"Plain"}},
		{one("stock", "outside", "4..4"), []string{"Lamp", "Plain"}},
		{one("weight", "between", "1.5..2"), []string{"Chair"}},
		{one("weight", "outside", "1.5..2"), []string{"Lamp", "Plain"}},
		{one("weight", "empty"), []string{"Plain"}},
		{one("weight", "filled"), []string{"Chair", "Lamp"}},
		{one("active", "is", "true"), []string{"Chair"}},
		{one("active", "is", "false"), []string{"Lamp", "Plain"}},
		{one("released_on", "between", "2026-01-10..2026-01-10"), []string{"Chair"}},
		{one("released_on", "between", "2026-02-01.."), []string{"Lamp"}},
		{one("released_on", "outside", "..2026-02-01"), []string{"Lamp", "Plain"}},
		{one("released_on", "empty"), []string{"Plain"}},
		{one("created_at", "between", now.Add(-time.Hour).Format(time.RFC3339)+".."+now.Add(time.Hour).Format(time.RFC3339)), all},
		{one("created_at", "outside", now.Add(-time.Hour).Format(time.RFC3339)+".."), nil},
		{one("price", "between", "..6"), []string{"Chair"}},
		{`{"any":[["name","is","lamp"],{"all":[["status","any_of","live"],["stock","between","..5"]]}]}`, []string{"Chair", "Lamp"}},
		{`{"all":[["name","contains","a"],{"any":[["active","is","true"],["weight","empty"]]}]}`, []string{"Chair", "Plain"}},
	} {
		if got := expressed(t, a, s, tt.expression); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.expression, got, tt.want)
		}
	}

	// The list's simple filters and search hold as well.
	got := list(t, a, s, screens.Request{Where: one("stock", "between", "4.."), Filters: []string{"status:live"}, Sort: "name"})
	if names := values(got, "name"); !slices.Equal(names, []string{"Chair"}) {
		t.Errorf("with a filter: got %v", names)
	}
}

func TestAnExpressionNamesItsRecords(t *testing.T) {
	t.Parallel()

	a, s, keys := sorted(t, resource.Of[testapp.Category]())
	seats := strconv.FormatInt(keys["Seats"], 10)

	got := list(t, a, s, screens.Request{Where: one("category", "any_of", seats, "999999")})
	want := []screens.AppliedWhere{{Field: "category", Choices: []screens.Choice{{Value: seats, Label: "Seats"}}}}
	if fmt.Sprint(got.Where) != fmt.Sprint(want) {
		t.Errorf("got %+v, want %+v", got.Where, want)
	}
}

func TestAnotherCurrencyIsOutside(t *testing.T) {
	t.Parallel()

	a, s, _ := sorted(t, resource.Of[testapp.Category]())

	for expression, want := range map[string][]string{
		one("price", "between", "1.."):   {"Chair", "Plain"},
		one("price", "between", "..6"):   {"Chair"},
		one("price", "outside", "..6"):   {"Lamp", "Plain"},
		one("price", "outside", "1..10"): {"Lamp", "Plain"},
	} {
		if got := expressed(t, a, s, expression); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", expression, got, want)
		}
	}
}

// group nests an expression in "all" groups, to the depth given.
func group(depth int, inner string) string {
	out := inner
	for range depth {
		out = `{"all":[` + out + `]}`
	}

	return out
}

func conditions(n int) string {
	return `{"any":[` + strings.TrimSuffix(strings.Repeat(`["name","is","chair"],`, n), ",") + `]}`
}

// long is an expression of exactly n characters.
func long(n int) string {
	text := one("name", "is", "chair")

	return text + strings.Repeat(" ", n-len(text))
}

func statuses(n int) string {
	values := make([]string, n)
	for i := range values {
		values[i] = "live"
	}

	return one("status", "any_of", values...)
}

func TestWhatAnExpressionRefuses(t *testing.T) {
	t.Parallel()

	a, s, _ := sorted(t, resource.Of[testapp.Category]())

	for name, expression := range map[string]string{
		"not JSON":                   "name",
		"not a group":                `["name","is","chair"]`,
		"a word":                     `"all"`,
		"nothing":                    `null`,
		"an empty object":            `{}`,
		"an empty group":             `{"all":[]}`,
		"an empty group inside":      `{"all":[{"any":[]}]}`,
		"another kind of group":      `{"none":[["name","is","chair"]]}`,
		"a key in capitals":          `{"ALL":[["name","is","chair"]]}`,
		"two keys":                   `{"all":[["name","is","chair"]],"any":[["name","is","lamp"]]}`,
		"a group that is no list":    `{"all":{"name":"chair"}}`,
		"a part that is nothing":     `{"all":[null]}`,
		"a part that is a word":      `{"all":["name"]}`,
		"a second value":             one("name", "is", "chair") + ` {}`,
		"text after it":              one("name", "is", "chair") + `x`,
		"no operator":                `{"all":[["name"]]}`,
		"a number for a field":       `{"all":[[1,"is","chair"]]}`,
		"a number for a value":       `{"all":[["stock","between",5]]}`,
		"an unknown field":           one("cost_note", "is", "x"),
		"a secret":                   one("api_token", "is", "x"),
		"a column in SQL":            one("name) or (1=1", "is", "x"),
		"an unknown operator":        one("name", "matches", "x"),
		"another kind's operator":    one("stock", "contains", "1"),
		"no empty to ask for":        one("stock", "empty"),
		"no value":                   one("name", "contains"),
		"two values":                 one("name", "contains", "a", "b"),
		"a value for empty":          one("description", "empty", "x"),
		"no text":                    one("name", "contains", " \t "),
		"a text too long":            one("name", "lacks", strings.Repeat("a", 201)),
		"a value too long":           one("stock", "between", strings.Repeat("1", 201)+".."),
		"an unknown choice":          one("status", "any_of", "live", "gone"),
		"an unknown choice left out": one("status", "none_of", "gone"),
		"no choice":                  one("status", "any_of"),
		"yes for true":               one("active", "is", "yes"),
		"a key that is no key":       one("category", "any_of", "abc"),
		"a record that is gone":      one("category", "any_of", "999999"),
		"a range that is a value":    one("stock", "between", "5"),
		"a range with no end":        one("stock", "between", ".."),
		"a range of words":           one("stock", "between", "a..b"),
		"a range of three":           one("stock", "between", "1..2..3"),
		"a day that isn't one":       one("released_on", "between", "2026-02-30.."),
		"a day for a moment":         one("created_at", "between", "2026-02-01.."),
		"too many conditions":        conditions(21),
		"too deep":                   group(3, group(1, `["name","is","chair"]`)),
		"too many values":            statuses(51),
		"too long":                   long(2001),
		"a zero byte":                "{\"all\":[[\"name\",\"is\",\"a\x00\"]]}",
		"a zero byte, escaped":       `{"all":[["name","contains","a\u0000"]]}`,
		// The second would replace the first, which would widen the list.
		"a key twice":             `{"all":[["name","is","chair"]],"all":[["name","is_not","chair"]]}`,
		"a key twice, further in": `{"all":[{"any":[["name","is","chair"]],"any":[["name","is_not","chair"]]}]}`,
		"not UTF-8":               "{\"all\":[[\"name\",\"is\",\"\xff\"]]}",
	} {
		_, err := s.List(a.ctx, screens.Request{Where: expression, Page: pagination.Page{Number: 1, Size: 25}})
		var refused *screens.Refused
		if !errors.As(err, &refused) || refused.Message != cantApply {
			t.Errorf("%s: got %v", name, err)
		}
	}

	for name, expression := range map[string]string{
		"twenty conditions": conditions(20),
		"three levels":      group(3, `["name","is","chair"]`),
		"fifty values":      statuses(50),
		"2,000 characters":  long(2000),
		"a text of 200":     one("name", "lacks", strings.Repeat("é", 200)),
	} {
		if _, err := s.List(a.ctx, screens.Request{Where: expression, Page: pagination.Page{Number: 1, Size: 25}}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	off := build(t, unfiltered{})[0]
	if _, err := off.List(a.ctx, screens.Request{Where: one("name", "is", "chair"), Page: pagination.Page{Number: 1, Size: 25}}); err == nil {
		t.Error("a resource without the advanced filter took one")
	}
}

type ownPosts struct{ resource.Base[testapp.Post] }

func (ownPosts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Post]{ViewAny: anyone, Scope: func(_ context.Context, q *model.Builder[testapp.Post]) *model.Builder[testapp.Post] {
		return q.WhereEq("team_id", 1)
	}}
}

func TestCountingByAnExpression(t *testing.T) {
	t.Parallel()

	a := start(t)
	ana := &testapp.User{Name: "Ana", Email: "ana@example.com", Password: "x"}
	ben := &testapp.User{Name: "Ben", Email: "ben@example.com", Password: "x"}
	create(t, a, ana, ben)
	post := func(author *testapp.User, team int64) *testapp.Post {
		return &testapp.Post{Title: "a", TeamID: team, AuthorID: author.ID, Price: testapp.Money{Currency: "EUR"}}
	}
	// Ana has two posts the policy shows and one it hides, Ben a hidden one.
	create(t, a, post(ana, 1), post(ana, 1), post(ana, 2), post(ben, 2))
	s := build(t, resource.Of[testapp.User](), ownPosts{})[0]

	for counted, want := range map[string][]string{
		"1..":  {"Ana"},
		"..0":  {"Ben"},
		"2..2": {"Ana"},
		"3..":  nil,
		"0..":  {"Ana", "Ben"},
		"..2":  {"Ana", "Ben"},
	} {
		if got := expressed(t, a, s, one("posts", "count", counted)); !slices.Equal(got, want) {
			t.Errorf("count %s: got %v, want %v", counted, got, want)
		}
	}
	for _, unreadable := range []string{"..", "1", "-1..", "1000001..", "..1000001", "x..", "1.5..", "+1.."} {
		_, err := s.List(a.ctx, screens.Request{Where: one("posts", "count", unreadable), Page: pagination.Page{Number: 1, Size: 25}})
		if err == nil {
			t.Errorf("count %s was read", unreadable)
		}
	}
}

func TestConditionsNeverTellWhatIsHidden(t *testing.T) {
	t.Parallel()

	a, s, keys := sorted(t, ownCategories{})
	seats, lights := strconv.FormatInt(keys["Seats"], 10), strconv.FormatInt(keys["Lights"], 10)

	for _, expression := range []string{
		one("category", "any_of", lights), one("category", "none_of", lights),
		// Leaving out the record that can't be seen would widen "none of".
		one("category", "none_of", seats, lights), one("category", "none_of", seats, "999999"),
	} {
		if _, err := s.List(a.ctx, screens.Request{Where: expression, Page: pagination.Page{Number: 1, Size: 25}}); err == nil {
			t.Errorf("%s: a hidden record was matched", expression)
		}
	}
	for expression, want := range map[string][]string{
		one("category", "any_of", seats, lights): {"Chair"},
		one("category", "none_of", seats, seats): {"Lamp", "Plain"},
		// What points at a hidden record looks like what points at none.
		one("category", "filled"): {"Chair"},
		one("category", "empty"):  {"Lamp", "Plain"},
	} {
		if got := expressed(t, a, s, expression); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", expression, got, want)
		}
	}

	refusedToThem := build(t, filterable(), closed[testapp.Category]{})[0]
	ctx := auth.WithUser(a.ctx, &testapp.User{ID: 1})
	for _, expression := range []string{one("category", "any_of", seats), one("category", "empty")} {
		if _, err := refusedToThem.List(ctx, screens.Request{Where: expression, Page: pagination.Page{Number: 1, Size: 25}}); err == nil {
			t.Errorf("%s: a refused resource's field was taken", expression)
		}
	}
}

type callers struct {
	resource.Base[testapp.Category]
}

type callersTeam struct{}

// A scope that reads something only the request has.
func (callers) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{ViewAny: anyone, Scope: func(ctx context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		team, _ := ctx.Value(callersTeam{}).(int)

		return q.WhereEq("team_id", team)
	}}
}

// A job whose related records differ from the request's would act on others.
func TestAnExpressionsRelatedRecordsAreInItsShape(t *testing.T) {
	t.Parallel()

	a, s, _ := sorted(t, callers{})
	asked := context.WithValue(a.ctx, callersTeam{}, 1)

	shape := func(ctx context.Context, where string) string {
		t.Helper()

		out, err := s.Shape(ctx, screens.Request{Where: where, Page: pagination.Page{Number: 1, Size: 25}})
		if err != nil {
			t.Fatal(err)
		}

		return out
	}
	for _, where := range []string{one("category", "empty"), one("category", "filled")} {
		first := shape(asked, where)
		if again := shape(asked, where); again != first {
			t.Errorf("%s: the same request has two shapes", where)
		}
		if shape(a.ctx, where) == first {
			t.Errorf("%s: another scope of the related records went unnoticed", where)
		}
	}
}

// Whatever is sent, a list reads nothing outside its scope.
func FuzzWhere(f *testing.F) {
	for _, seed := range []string{
		one("name", "contains", "a"), one("name", "lacks", "%"), one("id", "outside", "1.."),
		`{"any":[["name","is","x"],{"all":[["name","starts","'"],["team_id","between","0..9"]]}]}`,
		`{"all":[["name","is_not","theirs"]]}`, `{"all":[]}`, `{"any":[["team_id","between","2..2"]]}`, `[`,
	} {
		f.Add(seed)
	}
	client := testapp.New(f, nil)
	ctx := auth.WithUser(client.Context(), &testapp.User{ID: 1})
	for _, category := range []testapp.Category{{TeamID: 1, Name: "ours"}, {TeamID: 1, Name: "also ours"}, {TeamID: 2, Name: "theirs"}} {
		if err := model.Create(ctx, &category); err != nil {
			f.Fatal(err)
		}
	}
	s := build(f, scopedCategories{})[0]

	f.Fuzz(func(t *testing.T, expression string) {
		got, err := s.List(ctx, screens.Request{Where: expression, Page: pagination.Page{Number: 1, Size: 25}})
		var refused *screens.Refused
		switch {
		case errors.As(err, &refused):
		case err != nil:
			t.Fatalf("%q: %v", expression, err)
		default:
			for _, name := range values(got, "name") {
				if name == "theirs" {
					t.Fatalf("%q read outside the scope", expression)
				}
			}
		}
	})
}

// scopedCategories shows a team its own, with every column a field.
type scopedCategories struct{ ownCategories }

func (scopedCategories) Table() []column.Column {
	return []column.Column{column.Number("id"), column.Number("team_id"), column.Text("name")}
}
