package spec

import (
	"maps"
	"slices"

	"go.laravel.com/validation"
)

type FieldKind string

const (
	TextField     FieldKind = "text"
	TextareaField FieldKind = "textarea"
	EmailField    FieldKind = "email"
	NumberField   FieldKind = "number"
	DecimalField  FieldKind = "decimal"
	MoneyField    FieldKind = "money"
	SelectField   FieldKind = "select"
	ToggleField   FieldKind = "toggle"
	DateField     FieldKind = "date"
	DateTimeField FieldKind = "datetime"
	BelongsField  FieldKind = "belongs_to"
	// BelongsToMany holds several records, through a join table.
	BelongsToManyField FieldKind = "belongs_to_many"
	// MorphField holds one record of any of several models.
	MorphField FieldKind = "morph_to"
)

// Field is one input of a form.
type Field struct {
	Name, Label, Help, Placeholder           string
	Kind                                     FieldKind
	Required, ReadOnly, OnlyOnCreate, Unique bool
	Min, Max                                 *float64
	Pattern, PatternMessage                  string
	Default                                  any
	Options                                  []any
	Labels                                   map[any]string
	Currencies                               []string
	// Cents says a money integer is stored as number.Cents reads it.
	Cents       bool
	Rules       []validation.Rule
	VisibleWhen *Condition
}

func (f Field) Clone() Field {
	f.Min, f.Max = clone(f.Min), clone(f.Max)
	f.Options = slices.Clone(f.Options)
	f.Labels = maps.Clone(f.Labels)
	f.Currencies = slices.Clone(f.Currencies)
	f.Rules = slices.Clone(f.Rules)
	if f.VisibleWhen != nil {
		when := f.VisibleWhen.Clone()
		f.VisibleWhen = &when
	}

	return f
}

func clone[T any](value *T) *T {
	if value == nil {
		return nil
	}
	out := *value

	return &out
}

// Node is a part of a layout: a form's field, a detail page's column, or a box
// of further nodes.
type Node struct {
	Kind     string // field, column, stack, grid, section, tabs, tab, side
	Title    string
	Columns  int
	Field    *Field
	Column   *Column
	Children []Node
}

func (n Node) Clone() Node {
	if n.Field != nil {
		field := n.Field.Clone()
		n.Field = &field
	}
	if n.Column != nil {
		column := n.Column.Clone()
		n.Column = &column
	}
	n.Children = slices.Clone(n.Children)
	for i := range n.Children {
		n.Children[i] = n.Children[i].Clone()
	}

	return n
}

// Condition says when a field of a form is shown.
type Condition struct {
	Op    string `json:"op"` // eq, ne, in, gt, gte, lt, lte, empty, and, or, not
	Field string `json:"field,omitempty"`
	// Values are as written in Go; Texts are the same as text, filled at startup.
	Values []any       `json:"-"`
	Texts  []string    `json:"values,omitempty"`
	Of     []Condition `json:"of,omitempty"`
}

func (c Condition) Clone() Condition {
	c.Values = slices.Clone(c.Values)
	c.Texts = slices.Clone(c.Texts)
	c.Of = slices.Clone(c.Of)
	for i := range c.Of {
		c.Of[i] = c.Of[i].Clone()
	}

	return c
}
