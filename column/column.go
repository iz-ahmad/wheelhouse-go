// Package column describes the columns of a resource's list.
//
//	func (Products) Table() []column.Column {
//		return []column.Column{
//			column.Text("name").Sortable().Searchable(),
//			column.Money("price"),
//		}
//	}
//
// A column is named by the model's database column, by a money struct's prefix,
// or by a belongs_to relationship and a column of it, such as "category.name".
// Every method returns a changed copy.
package column

import (
	"context"
	"maps"
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Column is one column of a list.
type Column struct{ spec spec.Column }

// Tone is the color of a badge. Its text always says the value too.
type Tone string

// The tones a badge can have.
const (
	Neutral  Tone = "neutral"
	Positive Tone = "positive"
	Warning  Tone = "warning"
	Negative Tone = "negative"
	Info     Tone = "info"
)

func of(kind spec.Kind, name string) Column {
	return Column{spec.Column{Name: name, Kind: kind}}
}

// Text shows a string.
func Text(name string) Column { return of(spec.Text, name) }

// Number shows an integer or a float.
func Number(name string) Column { return of(spec.Number, name) }

// Decimal shows a numeric.Decimal without losing digits.
func Decimal(name string) Column { return of(spec.Decimal, name) }

// Money shows an amount with its currency.
func Money(name string) Column { return of(spec.Money, name) }

// Badge shows one of a few values as a colored label.
func Badge(name string) Column { return of(spec.Badge, name) }

// Boolean shows yes or no.
func Boolean(name string) Column { return of(spec.Boolean, name) }

// Date shows a calendar date.
func Date(name string) Column { return of(spec.Date, name) }

// DateTime shows a moment in the reader's time zone.
func DateTime(name string) Column { return of(spec.DateTime, name) }

// Label replaces the heading made from the name.
func (c Column) Label(label string) Column {
	c.spec.Label = label

	return c
}

// Help explains the column to the people reading it.
func (c Column) Help(text string) Column {
	c.spec.Help = text

	return c
}

// Sortable lets the list be ordered by this column.
func (c Column) Sortable() Column {
	c.spec.Sortable = true

	return c
}

// Searchable makes the search box look in this column. Text only.
func (c Column) Searchable() Column {
	c.spec.Searchable = true

	return c
}

// Editable lets the value be changed in place, by the rules of the form's
// field for the same column.
func (c Column) Editable() Column {
	c.spec.Editable = true

	return c
}

// Sum adds up the column under the list, over every record that matches and
// not only the page shown. Numbers and money only; money is added per currency.
func (c Column) Sum() Column { return c.totalled("sum") }

// Avg averages it, rounded half away from zero. Numbers and money only.
func (c Column) Avg() Column { return c.totalled("avg") }

// Min shows the smallest value. Numbers, money and dates.
func (c Column) Min() Column { return c.totalled("min") }

// Max shows the largest value. Numbers, money and dates.
func (c Column) Max() Column { return c.totalled("max") }

// Count shows how many records have a value.
func (c Column) Count() Column { return c.totalled("count") }

func (c Column) totalled(of string) Column {
	if !slices.Contains(c.spec.Totals, of) {
		c.spec.Totals = append(slices.Clone(c.spec.Totals), of)
	}

	return c
}

// Since shows how long ago a date was, such as "3 days ago".
func (c Column) Since() Column {
	c.spec.Since = true

	return c
}

// HiddenByDefault leaves the column out until a reader turns it on. It is not a
// permission: the list still sends its values.
func (c Column) HiddenByDefault() Column {
	c.spec.Hidden = true

	return c
}

// Currency is the ISO 4217 code of the amounts. A Decimal column holds whole
// units; a Money column on an integer holds ISO 4217 minor units, such as cents.
func (c Column) Currency(code string) Column {
	c.spec.Currency = code

	return c
}

// Cents reads a Money column's integer as number.Cents does: hundredths, or
// whole units for a currency without minor units. It differs from ISO 4217 for
// currencies such as KWD, which have three decimals.
func (c Column) Cents() Column {
	c.spec.Cents = true

	return c
}

// Tones colors a badge by its value.
func (c Column) Tones(tones map[any]Tone) Column {
	c.spec.Tones = make(map[any]string, len(tones))
	for value, tone := range tones {
		c.spec.Tones[value] = string(tone)
	}

	return c
}

// Labels names a badge's values.
func (c Column) Labels(labels map[any]string) Column {
	c.spec.Labels = maps.Clone(labels)

	return c
}

// Display writes the value as text of your own.
func (c Column) Display(show func(ctx context.Context, value any) string) Column {
	c.spec.Display = show

	return c
}

// Spec is the column as the panel reads it.
func (c Column) Spec() spec.Column {
	return c.spec.Clone()
}

// Node lets a column stand in a resource's Detail, the page a record is read on.
func (c Column) Node() spec.Node {
	column := c.Spec()

	return spec.Node{Kind: "column", Column: &column}
}
