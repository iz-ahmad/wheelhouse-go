// Package filter describes what a resource's list can be narrowed by.
//
//	func (Products) Filters() []filter.Filter {
//		return []filter.Filter{
//			filter.Select("status"),
//			filter.BelongsTo("category"),
//			filter.NumberRange("price").Currency("EUR"),
//		}
//	}
//
// A filter is named as a column is: by the model's database column, by a money
// struct's prefix, or by a belongs_to relationship. Without a Filters method the
// panel makes them from the table's columns. Every method returns a changed copy.
package filter

import (
	"maps"
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Filter is one way to narrow a list.
type Filter struct{ spec spec.Filter }

func of(kind spec.FilterKind, name string) Filter {
	return Filter{spec.Filter{Name: name, Kind: kind}}
}

// Select keeps the records that hold one of the chosen values.
func Select(name string) Filter { return of(spec.SelectFilter, name) }

// Boolean keeps the records that say yes, or those that say no.
func Boolean(name string) Filter { return of(spec.BooleanFilter, name) }

// BelongsTo keeps the records of one of the chosen related records. Name the
// relationship, whose model needs a resource.
func BelongsTo(name string) Filter { return of(spec.BelongsToFilter, name) }

// DateRange keeps the records dated between two days: a date.Date or a
// time.Time.
func DateRange(name string) Filter { return of(spec.DateRangeFilter, name) }

// NumberRange keeps the records between two numbers: an integer, a float, a
// numeric.Decimal or money.
func NumberRange(name string) Filter { return of(spec.NumberRangeFilter, name) }

// Label replaces the label made from the name.
func (f Filter) Label(label string) Filter {
	f.spec.Label = label

	return f
}

// Options are the values a Select offers. A type with an Options method needs
// none.
func (f Filter) Options(values ...any) Filter {
	f.spec.Options = slices.Clone(values)

	return f
}

// Labels names a Select's values.
func (f Filter) Labels(labels map[any]string) Filter {
	f.spec.Labels = maps.Clone(labels)

	return f
}

// Currency is the ISO 4217 code of the amounts a NumberRange takes. Money needs
// it, and a money struct is matched in that currency only.
func (f Filter) Currency(code string) Filter {
	f.spec.Currency = code

	return f
}

// Cents reads a money integer as number.Cents does, as a column's Cents does.
func (f Filter) Cents() Filter {
	f.spec.Cents = true

	return f
}

// Spec is the filter as the panel reads it.
func (f Filter) Spec() spec.Filter {
	out := f.spec
	out.Options = slices.Clone(out.Options)
	out.Labels = maps.Clone(out.Labels)

	return out
}
