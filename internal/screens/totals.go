package screens

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// How many currencies of a column are shown.
const mostCurrencies = 10

// Total is one total of a column: its value, or one for each currency.
type Total struct {
	Of string
	// Kind is how the values are written: the column's, or a number for a count.
	Kind   spec.Kind
	Values []TotalValue
	// More says some currencies were left out.
	More bool
}

// TotalValue is written as a list's cell of the column is.
type TotalValue struct {
	// Value is nil when there is nothing to total.
	Value    *string
	Currency string
	// Decimals is set for an amount that isn't in ISO 4217 minor units.
	Decimals *int
}

// Totals are the totals of the columns that ask for them, over every record the
// list of req pages through. fallback says the search engine didn't answer.
func (s *Screen) Totals(ctx context.Context, req Request) (totals map[string][]Total, fallback bool, err error) {
	var measures []records.Measure
	for _, c := range s.Columns {
		switch {
		case len(c.Totals) == 0:
		case c.Currency == nil:
			measures = append(measures, records.Measure{Column: c.Field.Name, Of: c.Totals})
		default:
			// Records are counted together, whatever their currency.
			if slices.Contains(c.Totals, "count") {
				measures = append(measures, records.Measure{Column: c.Field.Name, Of: []string{"count"}})
			}
			if slices.ContainsFunc(c.Totals, func(of string) bool { return of != "count" }) {
				measures = append(measures, records.Measure{Column: c.Field.Name, Unit: c.Currency.Name, Of: c.Totals})
			}
		}
	}
	totals = map[string][]Total{}
	if len(measures) == 0 {
		return totals, false, nil
	}

	query, _, _, _, err := s.matches(ctx, req)
	if err != nil {
		return nil, false, err
	}
	query.Total = s.counting()
	sums, err := s.from(req.Tab).Totals(ctx, query, measures, mostCurrencies+1)
	if err != nil {
		return nil, false, err
	}
	for _, c := range s.Columns {
		for _, of := range c.Totals {
			total := Total{Of: of, Kind: c.Kind, Values: []TotalValue{}}
			switch {
			case of == "count":
				total.Kind = spec.Number
				count := strconv.FormatInt(sums.Plain[c.Field.Name].Count, 10)
				total.Values = append(total.Values, TotalValue{Value: &count})
			case c.Currency == nil:
				total.Values = append(total.Values, totalled(c, of, c.Column.Currency, sums.Plain[c.Field.Name]))
			default:
				grouped := sums.Grouped[c.Field.Name]
				total.More = len(grouped) > mostCurrencies
				for _, unit := range grouped[:min(len(grouped), mostCurrencies)] {
					total.Values = append(total.Values, totalled(c, of, unit.Unit, unit))
				}
			}
			totals[c.Name] = append(totals[c.Name], total)
		}
	}

	return totals, sums.Fallback, nil
}

// totalled writes one total of c. code is its currency, if it has one.
func totalled(c Column, of, code string, sum records.Summed) TotalValue {
	var out TotalValue
	if c.Kind == spec.Money || c.Kind == spec.Decimal {
		out.Currency = code
		if c.Cents {
			decimals := currency.Decimals(code, true)
			out.Decimals = &decimals
		}
	}
	var value string
	switch {
	case of == "sum" && sum.Sum != nil:
		value = sum.Sum.String()
	case of == "avg" && sum.Sum != nil && sum.Count > 0:
		// Money is a whole number of its smallest unit.
		places := 0
		if c.Kind != spec.Money {
			places = max(2, decimals(*sum.Sum))
		}
		value = sum.Sum.Div(numeric.FromInt(sum.Count), places).String()
	case of == "min" && sum.Min != nil:
		value = format(c.Kind, reflect.ValueOf(sum.Min))
	case of == "max" && sum.Max != nil:
		value = format(c.Kind, reflect.ValueOf(sum.Max))
	default:
		return out
	}
	out.Value = &value

	return out
}

// decimals is how many places a number needs. PostgreSQL and MySQL answer with
// the column's own, zeros and all, and SQLite without them.
func decimals(number numeric.Decimal) int {
	_, fraction, _ := strings.Cut(number.String(), ".")

	return len(strings.TrimRight(fraction, "0"))
}

// totalled refuses a total the column can't have.
func (b builder) totalled(s *Screen) {
	for _, c := range s.Columns {
		numbers := c.Kind == spec.Number || c.Kind == spec.Decimal || c.Kind == spec.Money
		dates := c.Kind == spec.Date || c.Kind == spec.DateTime
		for _, of := range c.Totals {
			says := fmt.Sprintf("Table: column.%s(%q) has %s, ", constructor(c.Kind), c.Name, strings.ToUpper(of[:1])+of[1:])
			switch {
			case c.Relation != nil:
				b.add(says+"but a related column can't be totalled.", "Remove it.")
			case (of == "sum" || of == "avg") && !numbers:
				b.add(says+"which is for numbers and money.", "Remove it.")
			case (of == "min" || of == "max") && !numbers && !dates:
				b.add(says+"which is for numbers, money and dates.", "Remove it.")
			case s.Total == resource.NoTotal:
				b.add(says+"but Meta.Total is NoTotal, so the list isn't read to its end.", "Remove it, or choose another Total.")
			}
		}
	}
}
