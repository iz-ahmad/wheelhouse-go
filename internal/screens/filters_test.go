package screens_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type filtered[T any] struct {
	resource.Base[T]
	with []filter.Filter
}

func (f filtered[T]) Filters() []filter.Filter { return f.with }

type tabled[T any] struct {
	resource.Base[T]
	columns []column.Column
}

func (t tabled[T]) Table() []column.Column { return t.columns }

type Mood string

type Note struct {
	ID   int64
	Mood Mood
}

func kinds(s *screens.Screen) []string {
	var out []string
	for _, f := range s.Filters {
		out = append(out, f.Name+"("+string(f.Kind)+")")
	}

	return out
}

func TestFiltersAreDerivedFromTheTable(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		resources []resource.Resource
		want      []string
	}{
		"the derived table": {
			[]resource.Resource{resource.Of[testapp.Product](), resource.Of[testapp.Category]()},
			[]string{"category(belongs_to)", "status(select)", "created_at(date_range)"},
		},
		"the table's order": {
			[]resource.Resource{resource.Of[testapp.Product]().Only("name", "active", "released_on", "status")},
			[]string{"active(boolean)", "released_on(date_range)", "status(select)"},
		},
		"except": {
			[]resource.Resource{resource.Of[testapp.Product]().Except("status"), resource.Of[testapp.Category]()},
			[]string{"category(belongs_to)", "created_at(date_range)"},
		},
		"no resource for the related model": {
			[]resource.Resource{resource.Of[testapp.Product]()},
			[]string{"status(select)", "created_at(date_range)"},
		},
		"two columns of one relationship": {
			[]resource.Resource{
				tabled[testapp.Product]{columns: []column.Column{column.Text("category.name"), column.Number("category.team_id")}},
				resource.Of[testapp.Category](),
			},
			[]string{"category(belongs_to)"},
		},
		"values that aren't known": {[]resource.Resource{resource.Of[Note]()}, nil},
		"a badge's labels": {
			[]resource.Resource{tabled[testapp.Meeting]{columns: []column.Column{
				column.Text("name"), column.Badge("seats").Labels(map[any]string{2: "Pair", 1: "Solo"}),
				column.Number("ratio"), column.Money("fee"),
			}}},
			[]string{"seats(select)"},
		},
	} {
		if got := kinds(build(t, tt.resources...)[0]); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}

	status := build(t, resource.Of[testapp.Product]())[0].Filters[0]
	want := []screens.Choice{
		{Value: "draft", Label: "Draft", Translate: true},
		{Value: "live", Label: "Live", Translate: true},
		{Value: "out_of_stock", Label: "Out of stock", Translate: true},
	}
	if got := status.Choices(); !reflect.DeepEqual(got, want) || status.Label != "Status" {
		t.Errorf("%q: %+v", status.Label, got)
	}

	seats := build(t, tabled[testapp.Meeting]{columns: []column.Column{column.Badge("seats").Labels(map[any]string{2: "Pair", 1: "Solo"})}})[0].Filters[0]
	if got := seats.Choices(); len(got) != 2 || got[0].Value != "1" || got[0].Label != "Solo" || got[1].Label != "Pair" {
		t.Errorf("%+v", got)
	}
}

func TestNoFilterIsDerivedFromAMaskedColumn(t *testing.T) {
	t.Parallel()

	hide := func(context.Context, any) string { return "***" }
	columns := []column.Column{
		column.Badge("status").Display(hide), column.Date("released_on").Display(hide), column.Boolean("active"),
		column.Text("category.name"), column.Number("category.team_id").Display(hide),
	}
	built := build(t, tabled[testapp.Product]{columns: columns}, resource.Of[testapp.Category]())

	if got := kinds(built[0]); !slices.Equal(got, []string{"active(boolean)"}) {
		t.Errorf("got %v", got)
	}

	written := build(t, listing{columns: columns, filters: []filter.Filter{filter.DateRange("released_on")}}, resource.Of[testapp.Category]())
	if got := kinds(written[0]); !slices.Equal(got, []string{"released_on(date_range)"}) {
		t.Errorf("a filter the application names stays: got %v", got)
	}
}

func TestWrittenFiltersReplaceTheDerived(t *testing.T) {
	t.Parallel()

	built := build(t, filtered[testapp.Product]{with: []filter.Filter{
		filter.NumberRange("stock"), filter.NumberRange("price").Currency("EUR").Label("Cost"), filter.Boolean("active"),
	}})

	if got := kinds(built[0]); !slices.Equal(got, []string{"stock(number_range)", "price(number_range)", "active(boolean)"}) {
		t.Errorf("got %v", got)
	}
	if f := built[0].Filters; f[0].Label != "Stock" || f[1].Label != "Cost" || f[1].Filter.Currency != "EUR" || f[1].Currency == nil {
		t.Errorf("got %+v", f)
	}
}

func TestNoFilters(t *testing.T) {
	t.Parallel()

	for name, with := range map[string][]filter.Filter{"empty": {}, "nil": nil} {
		if got := build(t, filtered[testapp.Product]{with: with})[0].Filters; len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

type misshapen struct{ resource.Base[testapp.Product] }

func (misshapen) Filters() []string { return nil }

type shownAsMoney struct {
	filtered[testapp.Meeting]
}

func (shownAsMoney) Table() []column.Column {
	return []column.Column{column.Money("deposit").Currency("KWD").Cents()}
}

func built(t *testing.T, resources ...resource.Resource) string {
	t.Helper()

	var found problems.List
	screens.Build(resources, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		return err.Error()
	}

	return ""
}

func TestEveryMistakeInAFilterSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	product := func(filters ...filter.Filter) []resource.Resource {
		return []resource.Resource{filtered[testapp.Product]{with: filters}}
	}
	for name, tt := range map[string]struct {
		resources []resource.Resource
		says      []string
	}{
		"an unknown column": {product(filter.Select("stauts")),
			[]string{`Filters: no column "stauts" on testapp.Product, did you mean "status"?`}},
		"an unknown relationship": {product(filter.BelongsTo("categry")),
			[]string{`Filters: no relationship "categry" on testapp.Product, did you mean "category"?`}},
		"a secret": {product(filter.Select("api_token")),
			[]string{`Filters: "api_token" holds a secret`}},
		"listed twice": {product(filter.Select("status"), filter.Select("status")),
			[]string{`Filters: "status" is listed twice.`, "Remove one."}},
		"the wrong kind": {product(filter.Boolean("name")),
			[]string{`Filters: filter.Boolean("name") needs a bool, but Name is a string.`, "Use filter.Select."}},
		"a money struct": {product(filter.Select("price")),
			[]string{`Filters: filter.Select("price") needs a string or a number, but Price is a money struct.`, "Use filter.NumberRange."}},
		"nothing to choose": {product(filter.Select("name")),
			[]string{`Filters: filter.Select("name") has nothing to choose from.`, "Add Options"}},
		"an option of another type": {product(filter.Select("status").Options(1)),
			[]string{`Filters: filter.Select("status") has the option 1, which isn't a testapp.Status.`}},
		"a label of another type": {product(filter.Select("stock").Labels(map[any]string{"one": "One"})),
			[]string{`Filters: filter.Select("stock") has a label for "one", which isn't an int64.`}},
		"options where there are none": {product(filter.Boolean("active").Options(true)),
			[]string{`Filters: filter.Boolean("active") has Options, which are for Select.`}},
		"another relationship": {[]resource.Resource{filtered[testapp.Post]{with: []filter.Filter{filter.BelongsTo("tags")}}},
			[]string{`Filters: filter.BelongsTo("tags") is a belongs_to_many relationship, and only belongs_to is supported.`}},
		"no resource": {product(filter.BelongsTo("category")),
			[]string{`Filters: filter.BelongsTo("category") needs a resource for testapp.Category`, "resource.Of[testapp.Category]()"}},
		"the amount inside money": {product(filter.NumberRange("price_amount")),
			[]string{`Filters: filter.NumberRange("price_amount") is the amount inside price, without its currency.`, `Use filter.NumberRange("price")`}},
		"the amount inside money, with a currency": {product(filter.NumberRange("price_amount").Currency("EUR")),
			[]string{`Filters: filter.NumberRange("price_amount") is the amount inside price, without its currency.`}},
		"money without a currency": {product(filter.NumberRange("price")),
			[]string{`Filters: filter.NumberRange("price") needs a currency.`, `Currency("EUR")`}},
		"a number shown as money": {[]resource.Resource{shownAsMoney{filtered[testapp.Meeting]{with: []filter.Filter{filter.NumberRange("deposit")}}}},
			[]string{`Filters: filter.NumberRange("deposit") needs a currency.`}},
		"a badly written currency": {product(filter.NumberRange("price").Currency("eur")),
			[]string{`Filters: filter.NumberRange("price") has the currency "eur".`}},
		"a currency on a decimal": {product(filter.NumberRange("weight").Currency("EUR")),
			[]string{`Filters: filter.NumberRange("weight") has Currency, which is for money.`}},
		"cents without money": {product(filter.NumberRange("stock").Cents()),
			[]string{`Filters: filter.NumberRange("stock") has Cents, which is for money.`}},
		"a method Go never calls": {[]resource.Resource{misshapen{}},
			[]string{"Filters has the wrong signature", "func (misshapen) Filters() []filter.Filter"}},
	} {
		got := built(t, tt.resources...)
		for _, says := range tt.says {
			if !strings.Contains(got, says) {
				t.Errorf("%s: no %q in:\n%s", name, says, got)
			}
		}
	}
}

func catalog(t *testing.T) (app, *screens.Screen) {
	t.Helper()

	a := start(t)
	on := func(day int) *date.Date {
		return new(date.Of(time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)))
	}
	create(t, a,
		&testapp.Product{Name: "a", Status: testapp.Draft, Active: true, Stock: 5, Price: testapp.Money{Amount: 1000, Currency: "EUR"}, ReleasedOn: on(1), Weight: new(numeric.MustParse("1.5"))},
		&testapp.Product{Name: "b", Status: testapp.Live, Stock: 50, Price: testapp.Money{Amount: 2000, Currency: "EUR"}, ReleasedOn: on(31), Weight: new(numeric.MustParse("2"))},
		&testapp.Product{Name: "c", Status: testapp.OutOfStock, Active: true, Stock: 100, Price: testapp.Money{Amount: 15, Currency: "JPY"}},
	)

	return a, screen(t, filtered[testapp.Product]{with: []filter.Filter{
		filter.Select("status"), filter.Boolean("active"), filter.DateRange("released_on"),
		filter.NumberRange("stock"), filter.NumberRange("weight"), filter.NumberRange("price").Currency("EUR"),
	}})
}

func applied(l screens.List) []string {
	var out []string
	for _, f := range l.Filters {
		for _, c := range f.Choices {
			out = append(out, f.Name+":"+c.Value)
		}
	}

	return out
}

func TestWhatAFilterReads(t *testing.T) {
	t.Parallel()

	a, s := catalog(t)
	all := []string{"a", "b", "c"}

	for _, tt := range []struct {
		send []string
		want []string
		used []string
	}{
		{[]string{"status:live"}, []string{"b"}, []string{"status:live"}},
		{[]string{"status:live", "status:draft", "status:live"}, []string{"a", "b"}, []string{"status:draft", "status:live"}},
		{[]string{"status:live", "status:gone"}, []string{"b"}, []string{"status:live"}},
		{[]string{"active:false"}, []string{"b"}, []string{"active:false"}},
		{[]string{"active:true", "active:false", "active:maybe"}, []string{"b"}, []string{"active:false"}},
		{[]string{"released_on:2026-01-01..2026-01-31"}, []string{"a", "b"}, []string{"released_on:2026-01-01..2026-01-31"}},
		{[]string{"released_on:2026-01-02.."}, []string{"b"}, []string{"released_on:2026-01-02.."}},
		{[]string{"released_on:..2026-01-01"}, []string{"a"}, []string{"released_on:..2026-01-01"}},
		{[]string{"released_on:2026-01-31..2026-01-01"}, nil, []string{"released_on:2026-01-31..2026-01-01"}},
		{[]string{"released_on:.."}, all, nil},
		{[]string{"released_on:2026-01-01"}, all, nil},
		{[]string{"released_on:0999-01-01.."}, all, nil},
		{[]string{"released_on:2026-02-30.."}, all, nil},
		{[]string{"released_on:2026-01-01..soon"}, all, nil},
		{[]string{"stock:10..50"}, []string{"b"}, []string{"stock:10..50"}},
		{[]string{"stock:10..50", "stock:..5"}, []string{"a"}, []string{"stock:..5"}},
		{[]string{"stock:4.5.."}, all, []string{"stock:4.5.."}},
		{[]string{"stock:..4.5"}, nil, []string{"stock:..4.5"}},
		{[]string{"stock:5.5.."}, []string{"b", "c"}, []string{"stock:5.5.."}},
		{[]string{"stock:-4.5..5.5"}, []string{"a"}, []string{"stock:-4.5..5.5"}},
		{[]string{"stock:..99999999999"}, all, []string{"stock:..99999999999"}},
		{[]string{"stock:99999999999999999999.."}, all, nil},
		{[]string{"stock:1e3.."}, all, nil},
		{[]string{"stock:NaN.."}, all, nil},
		{[]string{"weight:1.6.."}, []string{"b"}, []string{"weight:1.6.."}},
		{[]string{"price:10..20"}, []string{"a", "b"}, []string{"price:10..20"}},
		{[]string{"price:10.001..19.999"}, nil, []string{"price:10.001..19.999"}},
		{[]string{"status:live", "stock:..10"}, nil, []string{"status:live", "stock:..10"}},
		{[]string{"status:" + strings.Repeat("x", 300)}, all, nil},
		{[]string{"status:li\x00ve", "status:\xff"}, all, nil},
	} {
		got := list(t, a, s, screens.Request{Sort: "name", Filters: tt.send})
		if names := values(got, "name"); !slices.Equal(names, tt.want) || got.Total.N != len(tt.want) {
			t.Errorf("%q: got %v of %v, want %v", tt.send, names, *got.Total, tt.want)
		}
		if used := applied(got); !slices.Equal(used, tt.used) {
			t.Errorf("%q: used %v, want %v", tt.send, used, tt.used)
		}
	}
}

func TestADateRangeOfMoments(t *testing.T) {
	t.Parallel()

	a := start(t)
	ten := time.Date(2026, 3, 8, 10, 0, 0, 0, time.UTC)
	create(t, a,
		&testapp.Meeting{Name: "ten", StartsAt: &ten},
		&testapp.Meeting{Name: "noon", StartsAt: new(ten.Add(2 * time.Hour))},
		&testapp.Meeting{Name: "never"},
	)
	s := screen(t, filtered[testapp.Meeting]{with: []filter.Filter{filter.DateRange("starts_at")}})

	for text, want := range map[string][]string{
		"2026-03-08T10:00:00Z..2026-03-08T12:00:00Z":           {"ten"},
		"2026-03-08T16:00:00+06:00..2026-03-08T18:00:00+06:00": {"ten"},
		"2026-03-08T10:00:00Z..":                               {"noon", "ten"},
		"..2026-03-08T12:00:00Z":                               {"ten"},
		"2026-03-08..2026-03-09":                               {"never", "noon", "ten"},
		"9999-12-31T23:00:00-02:00..":                          {"never", "noon", "ten"},
	} {
		got := values(list(t, a, s, screens.Request{Sort: "name", Filters: []string{"starts_at:" + text}}), "name")
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", text, got, want)
		}
	}
}

func TestANumberRangeIncludesASinglePrecisionBoundary(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.Gauge{Name: "low", Reading: 0.1}, &testapp.Gauge{Name: "high", Reading: 4.7})
	s := screen(t, filtered[testapp.Gauge]{with: []filter.Filter{filter.NumberRange("reading")}})

	for text, want := range map[string][]string{
		"4.7..":    {"high"},
		"4.7..4.7": {"high"},
		"..0.1":    {"low"},
		"0.1..4.7": {"high", "low"},
		"4.8..":    nil,
	} {
		got := values(list(t, a, s, screens.Request{Sort: "name", Filters: []string{"reading:" + text}}), "name")
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", text, got, want)
		}
	}
}

func TestUnknownFiltersAreLeftOut(t *testing.T) {
	t.Parallel()

	a, s := catalog(t)

	for _, send := range []string{"nope:1", "status", "status:gone", "status:", ":live", "", "password:x", "api_token:x"} {
		got := list(t, a, s, screens.Request{Filters: []string{send}})
		if len(got.Rows) != 3 || len(got.Filters) != 0 {
			t.Errorf("%q: %d rows, applied %+v", send, len(got.Rows), got.Filters)
		}
	}
}

func shelves(t *testing.T) (app, *testapp.Category, *testapp.Category) {
	t.Helper()

	a := start(t)
	mine, theirs := &testapp.Category{TeamID: 1, Name: "Mine"}, &testapp.Category{TeamID: 2, Name: "Theirs"}
	create(t, a, mine, theirs)
	for i, category := range []*int64{&mine.ID, &theirs.ID, nil} {
		p := product(strconv.Itoa(i))
		p.CategoryID = category
		create(t, a, p)
	}

	return a, mine, theirs
}

func key(id int64) string { return strconv.FormatInt(id, 10) }

func TestAFilterNeverReachesAHiddenRecord(t *testing.T) {
	t.Parallel()

	a, mine, theirs := shelves(t)
	s := build(t, resource.Of[testapp.Product](), ownCategories{})[0]

	got := list(t, a, s, screens.Request{Sort: "name", Filters: []string{"category:" + key(theirs.ID)}})
	if len(got.Rows) != 3 || len(got.Filters) != 0 {
		t.Errorf("a hidden category narrows the list to %d, applied %+v", len(got.Rows), got.Filters)
	}

	got = list(t, a, s, screens.Request{Sort: "name", Filters: []string{"category:" + key(theirs.ID), "category:" + key(mine.ID)}})
	want := []screens.Applied{{Name: "category", Choices: []screens.Choice{{Value: key(mine.ID), Label: "Mine"}}}}
	if !slices.Equal(values(got, "name"), []string{"0"}) || !reflect.DeepEqual(got.Filters, want) {
		t.Errorf("got %v, applied %+v", values(got, "name"), got.Filters)
	}

	options, more, err := s.FilterOptions(a.ctx, "category", "")
	if err != nil || more || len(options) != 1 || options[0].Label != "Mine" {
		t.Errorf("options: %+v, %v, %v", options, more, err)
	}
	for _, name := range []string{"status", "nope"} {
		var failed interface{ StatusCode() int }
		if _, _, err := s.FilterOptions(a.ctx, name, ""); !errors.As(err, &failed) || failed.StatusCode() != 404 {
			t.Errorf("options of %s: %v", name, err)
		}
	}

	hidden := build(t, resource.Of[testapp.Product](), hiddenCategories{})[0]
	offered, err := hidden.Offered(a.ctx)
	if err != nil || slices.ContainsFunc(offered, func(f screens.Filter) bool { return f.Name == "category" }) || len(offered) != 2 {
		t.Errorf("offered %+v, %v", offered, err)
	}
	got = list(t, a, hidden, screens.Request{Filters: []string{"category:" + key(mine.ID)}})
	if len(got.Rows) != 3 || len(got.Filters) != 0 {
		t.Errorf("a refused resource narrows the list to %d, applied %+v", len(got.Rows), got.Filters)
	}
	var denial *auth.Denial
	if _, _, err := hidden.FilterOptions(a.ctx, "category", ""); !errors.As(err, &denial) {
		t.Errorf("options of a refused resource: %v", err)
	}
}

func TestAKeyThatCannotExistIsLeftOut(t *testing.T) {
	t.Parallel()

	a, mine, _ := shelves(t)
	s := build(t, resource.Of[testapp.Product](), resource.Of[testapp.Category]())[0]

	for _, send := range []string{"99999999999999999999", "99999999999", "abc", "-1", "0", "1.0", " "} {
		got := list(t, a, s, screens.Request{Filters: []string{"category:" + send}})
		if len(got.Rows) != 3 || len(got.Filters) != 0 {
			t.Errorf("%q: %d rows, applied %+v", send, len(got.Rows), got.Filters)
		}
	}
	got := list(t, a, s, screens.Request{Filters: []string{"category:" + key(mine.ID), "category:abc"}})
	if len(got.Rows) != 1 {
		t.Errorf("one good key among bad ones: %d rows", len(got.Rows))
	}
}

func TestAMoneyRangeKeepsToItsCurrency(t *testing.T) {
	t.Parallel()

	a := start(t)
	for name, price := range map[string]testapp.Money{
		"ten": {Amount: 1000, Currency: "EUR"}, "twenty": {Amount: 2000, Currency: "EUR"},
		"yen": {Amount: 15, Currency: "JPY"}, "dinar": {Amount: 1500, Currency: "KWD"},
	} {
		p := product(name)
		p.Price = price
		create(t, a, p)
	}

	for name, tt := range map[string]struct {
		filter filter.Filter
		send   string
		want   []string
	}{
		"euros":                {filter.NumberRange("price").Currency("EUR"), "price:10..20", []string{"ten", "twenty"}},
		"yen, without cents":   {filter.NumberRange("price").Currency("JPY"), "price:15..15", []string{"yen"}},
		"dinars have three":    {filter.NumberRange("price").Currency("KWD"), "price:1..2", []string{"dinar"}},
		"dinars read as cents": {filter.NumberRange("price").Currency("KWD").Cents(), "price:10..20", []string{"dinar"}},
	} {
		s := screen(t, filtered[testapp.Product]{with: []filter.Filter{tt.filter}})
		got := values(list(t, a, s, screens.Request{Sort: "name", Filters: []string{tt.send}}), "name")
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestASelectOnANumber(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.Meeting{Name: "solo", Seats: 1}, &testapp.Meeting{Name: "pair", Seats: 2}, &testapp.Meeting{Name: "crowd", Seats: 200})
	s := screen(t, filtered[testapp.Meeting]{with: []filter.Filter{filter.Select("seats").Options(1, 2)}})

	got := values(list(t, a, s, screens.Request{Sort: "name", Filters: []string{"seats:2", "seats:1", "seats:200"}}), "name")
	if !slices.Equal(got, []string{"pair", "solo"}) {
		t.Errorf("got %v", got)
	}
}
