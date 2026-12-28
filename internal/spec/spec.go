// Package spec holds what a column is, so that the public column package and
// the code that builds screens agree on it.
package spec

import (
	"context"
	"maps"
	"slices"
)

type Kind string

const (
	Text     Kind = "text"
	Number   Kind = "number"
	Decimal  Kind = "decimal"
	Money    Kind = "money"
	Badge    Kind = "badge"
	Boolean  Kind = "boolean"
	Date     Kind = "date"
	DateTime Kind = "datetime"
)

type Column struct {
	Name, Label, Help    string
	Kind                 Kind
	Sortable, Searchable bool
	Since                bool
	Editable             bool
	// Totals are "sum", "avg", "min", "max" and "count", in the order asked.
	Totals []string
	// Hidden leaves the column out until a reader turns it on.
	Hidden   bool
	Currency string
	// Cents says a money integer is stored as number.Cents reads it.
	Cents   bool
	Tones   map[any]string
	Labels  map[any]string
	Display func(ctx context.Context, value any) string
}

// Clone is a copy that shares nothing with c.
func (c Column) Clone() Column {
	c.Tones = maps.Clone(c.Tones)
	c.Labels = maps.Clone(c.Labels)
	c.Totals = slices.Clone(c.Totals)

	return c
}
