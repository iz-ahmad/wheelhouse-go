package screens

import (
	"context"
	"encoding"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// MostFilterValues is how many filter values a request may carry.
const MostFilterValues = 100

// How much of one value is read.
const longestFilter = 200

// Filter is a way to narrow a list, tied to the model.
type Filter struct {
	spec.Filter
	// Column is what it matches: the amount, for money, and the foreign key,
	// for a relationship.
	Column meta.Column
	// Currency is set for a money struct.
	Currency *meta.Column
	Relation *meta.Relation
	// Related decides what the picker offers.
	Related *Screen
}

// Applied is a filter a list was narrowed by.
type Applied struct {
	Name string
	// Choices are what was matched: each value of a select or a picker with its
	// label, or a range as it was read.
	Choices []Choice
}

// Choices are what a select offers.
func (f Filter) Choices() []Choice {
	var choices []Choice
	for _, value := range texts(f.Options) {
		label, translate := said(f.Labels, value, value)
		choices = append(choices, Choice{Value: value, Label: label, Translate: translate})
	}

	return choices
}

type filtering interface{ Filters() []filter.Filter }

var filterConstructors = map[spec.FilterKind]string{
	spec.SelectFilter: "Select", spec.BooleanFilter: "Boolean", spec.BelongsToFilter: "BelongsTo",
	spec.DateRangeFilter: "DateRange", spec.NumberRangeFilter: "NumberRange",
}

// filters ties the resource's filters, written or derived from its table, to
// the model.
func (b builder) filters(s *Screen, built []*Screen) {
	written, ok := b.resource.(filtering)
	var listed []spec.Filter
	if ok {
		for _, f := range written.Filters() {
			listed = append(listed, f.Spec())
		}
	} else {
		listed = derivedFilters(b.model, s.Columns)
	}

	seen := map[string]bool{}
	for _, f := range listed {
		if seen[f.Name] {
			b.add(fmt.Sprintf("Filters: %q is listed twice.", f.Name), "Remove one.")

			continue
		}
		seen[f.Name] = true
		if tied, ok := b.tieFilter(s, f, built); ok {
			s.Filters = append(s.Filters, tied)
		}
	}
}

// The filters of a table's columns: those whose values the panel knows. A column
// masked with Display gets none: matching it would tell what the mask hides.
func derivedFilters(model *meta.Model, columns []Column) []spec.Filter {
	var out []spec.Filter
	related := map[string]bool{}
	for _, c := range columns {
		if c.Hidden {
			continue
		}
		f := spec.Filter{Name: c.Name}
		switch {
		case c.Relation != nil:
			if c.Related == nil || c.Reach != nil || related[c.Relation.Name] {
				continue
			}
			related[c.Relation.Name] = true
			f.Name, f.Kind = c.Relation.Name, spec.BelongsToFilter
		case c.Currency != nil || c.Field.Name == model.Key.Name:
			continue
		default:
			switch c.Field.Family {
			case meta.Boolean:
				f.Kind = spec.BooleanFilter
			case meta.Date, meta.DateTime:
				f.Kind = spec.DateRangeFilter
			case meta.Text, meta.Enum, meta.Number:
				if len(knownValues(c.Field, c, spec.Filter{})) == 0 {
					continue
				}
				f.Kind = spec.SelectFilter
			default:
				continue
			}
		}
		if !masked(columns, f.Name) {
			out = append(out, f)
		}
	}

	return out
}

// What a select can offer: its own options, the type's, or the values that have
// a label. A column's labels of another type are no values of this one.
func knownValues(field meta.Column, shown Column, f spec.Filter) []any {
	if len(f.Options) > 0 {
		return f.Options
	}
	if options := optionsOf(field.Type); len(options) > 0 {
		return options
	}
	labels := f.Labels
	if len(labels) == 0 && shown.Kind == spec.Badge {
		labels = map[any]string{}
		for value, label := range shown.Labels {
			if holds(meta.ValueType(field.Type), value) {
				labels[value] = label
			}
		}
	}
	var values []any
	for value := range labels {
		values = append(values, value)
	}
	slices.SortFunc(values, func(a, b any) int {
		x, y := texts([]any{a, b})[0], texts([]any{a, b})[1]
		if n, m := len(x), len(y); n != m && field.Family == meta.Number {
			return n - m
		}

		return strings.Compare(x, y)
	})

	return values
}

func (b builder) tieFilter(s *Screen, f spec.Filter, built []*Screen) (Filter, bool) {
	tied := Filter{Filter: f}
	call := fmt.Sprintf("filter.%s(%q)", filterConstructors[f.Kind], f.Name)

	// The table's column of the same name says how the value is shown.
	var shown Column
	if at := slices.IndexFunc(s.Columns, func(c Column) bool { return c.Relation == nil && c.Name == f.Name }); at >= 0 {
		shown = s.Columns[at]
	}

	moneyStruct := false
	if f.Kind == spec.BelongsToFilter {
		relation, related, ok := b.relation("Filters", call, f.Name, built)
		if !ok {
			return Filter{}, false
		}
		tied.Relation, tied.Related = &relation, related
		tied.Column, _ = b.model.Column(relation.ForeignKey)
	} else {
		column, ok := b.model.Column(f.Name)
		if !ok {
			amount, unit, money := b.model.Money(f.Name)
			if !money {
				b.unknown("Filters", f.Name, b.model.Type, "column", b.names())

				return Filter{}, false
			}
			column, tied.Currency, moneyStruct = amount, &unit, true
		} else if name, inside := strings.CutSuffix(f.Name, "_amount"); inside && f.Kind == spec.NumberRangeFilter {
			if _, _, money := b.model.Money(name); money {
				b.add(fmt.Sprintf("Filters: %s is the amount inside %s, without its currency.", call, name),
					fmt.Sprintf("Use filter.NumberRange(%q), with its Currency.", name))

				return Filter{}, false
			}
		}
		tied.Column = column
	}
	if tied.Column.Secret || tied.Currency != nil && tied.Currency.Secret {
		b.secret("Filters", f.Name)

		return Filter{}, false
	}
	if tied.Label == "" {
		switch {
		case tied.Relation != nil:
			tied.Label = words(tied.Relation.Name)
		case shown.Label != "":
			tied.Label = shown.Label
		default:
			tied.Label = words(f.Name)
		}
	}

	if !b.fitFilter(call, tied, moneyStruct) {
		return Filter{}, false
	}
	if f.Kind != spec.SelectFilter {
		for _, option := range []struct {
			name  string
			given bool
		}{{"Options", f.Options != nil}, {"Labels", f.Labels != nil}} {
			if option.given {
				b.add(fmt.Sprintf("Filters: %s has %s, which are for Select.", call, option.name), "Remove them.")

				return Filter{}, false
			}
		}
	}
	if !b.filterUnits(call, &tied, shown, moneyStruct) {
		return Filter{}, false
	}
	if f.Kind == spec.SelectFilter {
		return b.filterOptions(call, tied, shown)
	}

	return tied, true
}

// Whether the kind of filter can match the column.
func (b builder) fitFilter(call string, f Filter, moneyStruct bool) bool {
	if f.Kind == spec.BelongsToFilter {
		return true
	}
	family := f.Column.Family
	fits, needs := false, ""
	switch f.Kind {
	case spec.SelectFilter:
		fits, needs = family == meta.Text || family == meta.Enum || family == meta.Number, "a string or a number"
	case spec.BooleanFilter:
		fits, needs = family == meta.Boolean, "a bool"
	case spec.DateRangeFilter:
		fits, needs = family == meta.Date || family == meta.DateTime, "a date.Date or a time.Time"
	case spec.NumberRangeFilter:
		fits, needs = family == meta.Number || family == meta.Decimal, "a number"
	}
	switch {
	case moneyStruct && f.Kind != spec.NumberRangeFilter:
		b.add(fmt.Sprintf("Filters: %s needs %s, but %s is a money struct.", call, needs, structField(f.Column)), "Use filter.NumberRange.")
	case !fits:
		b.add(fmt.Sprintf("Filters: %s needs %s, but %s is %s.", call, needs, f.Column.Field, article(f.Column.Type)), filterSuggestion(family))
	default:
		return true
	}

	return false
}

func filterSuggestion(family meta.Family) string {
	switch family {
	case meta.Text, meta.Enum:
		return "Use filter.Select."
	case meta.Boolean:
		return "Use filter.Boolean."
	case meta.Date, meta.DateTime:
		return "Use filter.DateRange."
	case meta.Number, meta.Decimal:
		return "Use filter.NumberRange."
	default:
		return ""
	}
}

// Money is typed in whole units, so it needs to say how its integers are read.
func (b builder) filterUnits(call string, f *Filter, shown Column, moneyStruct bool) bool {
	whole := f.Kind == spec.NumberRangeFilter && f.Column.Family == meta.Number && !isFloat(f.Column.Type)
	code := f.Filter.Currency
	switch {
	case code != "" && !whole:
		b.add(fmt.Sprintf("Filters: %s has Currency, which is for money.", call), "Remove it.")
	case code != "" && !currencyCode.MatchString(code):
		b.add(fmt.Sprintf("Filters: %s has the currency %q.", call, code), `Write its three-letter code, such as "EUR".`)
	case code == "" && f.Kind == spec.NumberRangeFilter && (moneyStruct || shown.Kind == spec.Money):
		b.add(fmt.Sprintf("Filters: %s needs a currency.", call), `Add Currency, such as Currency("EUR").`)
	case code == "" && f.Cents:
		b.add(fmt.Sprintf("Filters: %s has Cents, which is for money.", call), "Remove it.")
	default:
		f.Cents = f.Cents || code != "" && shown.Cents

		return true
	}

	return false
}

func (b builder) filterOptions(call string, f Filter, shown Column) (Filter, bool) {
	want := meta.ValueType(f.Column.Type)
	values := knownValues(f.Column, shown, f.Filter)
	if len(values) == 0 {
		b.add(fmt.Sprintf("Filters: %s has nothing to choose from.", call),
			fmt.Sprintf("Add Options, or give %s an Options method.", want))

		return Filter{}, false
	}
	fine := true
	wrong := func(what string, value any) {
		if !holds(want, value) {
			b.add(fmt.Sprintf("Filters: %s has %s %#v, which isn't %s.", call, what, value, article(want)), "")
			fine = false
		}
	}
	for _, value := range values {
		wrong("the option", value)
	}
	for value := range f.Labels {
		wrong("a label for", value)
	}
	if !fine {
		return Filter{}, false
	}
	f.Options = converted(f.Column, values)
	if f.Labels == nil {
		f.Labels = shown.Labels
	}

	return f, true
}

// A constant such as 1 is matched as the column's own type.
func converted(column meta.Column, values []any) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = reflect.ValueOf(value).Convert(meta.ValueType(column.Type)).Interface()
	}

	return out
}

// Offered are the filters the user in ctx may use: not the picker of a resource
// that is refused to them.
func (s *Screen) Offered(ctx context.Context) ([]Filter, error) {
	var out []Filter
	for _, f := range s.Filters {
		if f.Related != nil {
			seen, err := allowed(f.Related.MayViewAny(ctx))
			if err != nil {
				return nil, err
			}
			if !seen {
				continue
			}
		}
		out = append(out, f)
	}

	return out, nil
}

// FilterOptions are the records a filter's picker offers, or those of a field
// of the advanced filter, and whether there are more.
func (s *Screen) FilterOptions(ctx context.Context, name, search string) ([]Option, bool, error) {
	picks := func(f Filter) bool { return f.Name == name && f.Relation != nil }
	if at := slices.IndexFunc(s.Filters, picks); at >= 0 {
		return offer(ctx, s.Filters[at].Related, s.Filters[at].Relation, search, nil)
	}
	if at := slices.IndexFunc(s.Conditions, func(c Condition) bool { return picks(c.Filter) }); at >= 0 {
		return offer(ctx, s.Conditions[at].Related, s.Conditions[at].Relation, search, nil)
	}

	return nil, false, web.Errorf(http.StatusNotFound, "Not Found")
}

// narrow reads a request's filters, each "name:value". What the list has no use
// for is left out, and the second result says what wasn't.
func (s *Screen) narrow(ctx context.Context, sent []string) ([]records.Match, []Applied, error) {
	given := map[string][]string{}
	for _, item := range sent[:min(len(sent), MostFilterValues)] {
		if utf8.RuneCountInString(item) > longestFilter || !utf8.ValidString(item) || strings.ContainsRune(item, 0) {
			continue
		}
		if name, value, ok := strings.Cut(item, ":"); ok && value != "" {
			given[name] = append(given[name], value)
		}
	}
	if len(given) == 0 {
		return nil, nil, nil
	}
	offered, err := s.Offered(ctx)
	if err != nil {
		return nil, nil, err
	}

	var matches []records.Match
	var applied []Applied
	for _, f := range offered {
		values := given[f.Name]
		if len(values) == 0 {
			continue
		}
		var match records.Match
		var choices []Choice
		switch f.Kind {
		case spec.SelectFilter:
			match, choices = f.chosen(values)
		case spec.BooleanFilter:
			match, choices = f.answered(values)
		case spec.BelongsToFilter:
			if match, choices, err = f.picked(ctx, values); err != nil {
				return nil, nil, err
			}
		default:
			match, choices = f.between(values)
		}
		if len(choices) == 0 {
			continue
		}
		matches = append(matches, match)
		if f.Currency != nil {
			matches = append(matches, records.Match{Column: f.Currency.Name, In: []any{f.Filter.Currency}})
		}
		applied = append(applied, Applied{Name: f.Name, Choices: choices})
	}

	return matches, applied, nil
}

func (f Filter) chosen(values []string) (records.Match, []Choice) {
	match := records.Match{Column: f.Column.Name}
	var choices []Choice
	for i, choice := range f.Choices() {
		if slices.Contains(values, choice.Value) {
			match.In = append(match.In, f.Options[i])
			choices = append(choices, choice)
		}
	}

	return match, choices
}

// The last yes or no counts.
func (f Filter) answered(values []string) (records.Match, []Choice) {
	for _, value := range slices.Backward(values) {
		if value == "true" || value == "false" {
			label := "No"
			if value == "true" {
				label = "Yes"
			}

			return records.Match{Column: f.Column.Name, In: []any{value == "true"}},
				[]Choice{{Value: value, Label: label, Translate: true}}
		}
	}

	return records.Match{}, nil
}

// picked matches the chosen records that the user may see, so that a filter
// can't be used to find out what points at a hidden one.
func (f Filter) picked(ctx context.Context, values []string) (records.Match, []Choice, error) {
	related := f.Related
	owner, ok := related.Model.Column(f.Relation.OwnerKey)
	if !ok {
		return records.Match{}, nil, fmt.Errorf("wheelhouse: %s has no column %q", related.Model.Type, f.Relation.OwnerKey)
	}
	var keys []any
	for _, value := range values {
		if key, ok := parseKey(related.Model, owner, value); ok && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return records.Match{}, nil, nil
	}

	title := related.Model.Title()
	page, err := related.Source.List(ctx, records.Query{
		Scope:   related.Visible(ctx),
		Matches: []records.Match{{Column: owner.Name, In: keys}},
		Columns: []string{owner.Name, title.Name},
		Sort:    related.Model.Key.Name,
		Key:     related.Model.Key.Name,
		Page:    pagination.Page{Number: 1, Size: len(keys)},
		Total:   records.None,
	})
	if err != nil {
		return records.Match{}, nil, err
	}

	match := records.Match{Column: f.Column.Name}
	var choices []Choice
	for _, record := range page.Records {
		value := reflect.ValueOf(record).Elem()
		key, ok := plain(fieldOf(value, owner.Index))
		if !ok {
			continue
		}
		choice := Choice{Value: keyOf(value, owner), Label: Text(value, title)}
		if choice.Label == "" {
			choice.Label = choice.Value
		}
		choices = append(choices, choice)
		match.In = append(match.In, widened(key))
	}

	return match, choices, nil
}

// parseKey reads a typed key as its column's type, when it could be one.
func parseKey(model *meta.Model, column meta.Column, text string) (any, bool) {
	t := meta.ValueType(column.Type)
	if textual(t) {
		value := reflect.New(t)
		reader, ok := value.Interface().(encoding.TextUnmarshaler)
		if !ok || reader.UnmarshalText([]byte(text)) != nil {
			return nil, false
		}

		return value.Elem().Interface(), true
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, t.Bits())

		return n, err == nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(text, 10, t.Bits())

		return int64(min(n, math.MaxInt64)), err == nil && n <= math.MaxInt64
	case reflect.String:
		if uuidColumn(model, column) {
			_, err := uuid.Parse(text)

			return text, err == nil
		}

		return text, true
	default:
		return text, true
	}
}

// An integer is matched as an int64, which every database compares.
func widened(v reflect.Value) any {
	switch {
	case v.CanInt():
		return v.Int()
	case v.CanUint() && v.Uint() <= math.MaxInt64:
		return int64(v.Uint()) //nolint:gosec // Just bounded.
	default:
		return v.Interface()
	}
}

// between reads the last range that can be read.
func (f Filter) between(values []string) (records.Match, []Choice) {
	for _, text := range slices.Backward(values) {
		from, to, ok := strings.Cut(text, "..")
		if !ok || from == "" && to == "" {
			continue
		}
		match := records.Match{Column: f.Column.Name}
		low, lowOK := f.bound(from, true)
		high, highOK := f.bound(to, false)
		if !lowOK || !highOK {
			continue
		}
		match.From = low
		if f.Kind == spec.DateRangeFilter && f.Column.Family == meta.DateTime {
			match.Before = high
		} else {
			match.To = high
		}

		return match, []Choice{{Value: text}}
	}

	return records.Match{}, nil
}

var plainNumber = regexp.MustCompile(`^-?[0-9]{1,40}(\.[0-9]{1,40})?$`)

// bound reads one end of a range as the column's type. An end left empty is
// nil. up rounds a fraction for an integer column into the range.
func (f Filter) bound(text string, up bool) (any, bool) {
	switch {
	case text == "":
		return nil, true
	case f.Kind == spec.DateRangeFilter:
		written := time.DateOnly
		if f.Column.Family == meta.DateTime {
			written = time.RFC3339
		}
		moment, err := time.Parse(written, text)
		moment = moment.UTC()
		if err != nil || moment.Year() < 1000 || moment.Year() > 9999 {
			return nil, false
		}
		if f.Column.Family == meta.DateTime {
			return moment, true
		}

		return date.Of(moment), true
	case !plainNumber.MatchString(text):
		return nil, false
	case f.Column.Family == meta.Decimal:
		d, err := numeric.Parse(text)

		return d, err == nil
	case isFloat(f.Column.Type):
		// A single-precision column holds its own rounding of a number.
		n, err := strconv.ParseFloat(text, meta.ValueType(f.Column.Type).Bits())

		return n, err == nil
	default:
		places := 0
		if f.Filter.Currency != "" {
			places = currency.Decimals(f.Filter.Currency, f.Cents)
		}

		return whole(text, places, up)
	}
}

// whole is a number in units of 10^-places, rounded up or down to an int64.
func whole(text string, places int, up bool) (any, bool) {
	number, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, false
	}
	number.Mul(number, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)))
	// DivMod rounds down for a positive divisor.
	out, rest := new(big.Int).DivMod(number.Num(), number.Denom(), new(big.Int))
	if up && rest.Sign() != 0 {
		out.Add(out, big.NewInt(1))
	}

	return out.Int64(), out.IsInt64()
}
