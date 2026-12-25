// Package cond says when a field of a form is shown:
//
//	field.Date("published_on").VisibleWhen(cond.Eq("status", models.Live))
//
// A condition reads the form's other fields by name. A hidden field reads as
// empty, and an empty value matches only Empty, Ne and what Not makes of the
// others.
package cond

import (
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Condition is one test, or several joined.
type Condition struct{ spec spec.Condition }

// Eq holds when the field has the value.
func Eq(field string, value any) Condition { return compare("eq", field, value) }

// Ne holds when the field doesn't have the value.
func Ne(field string, value any) Condition { return compare("ne", field, value) }

// In holds when the field has one of the values.
func In(field string, values ...any) Condition { return compare("in", field, values...) }

// Gt holds when the field is over the value: numbers by size, dates and other
// text by order.
func Gt(field string, value any) Condition { return compare("gt", field, value) }

// Gte holds when the field is the value or over it.
func Gte(field string, value any) Condition { return compare("gte", field, value) }

// Lt holds when the field is under the value.
func Lt(field string, value any) Condition { return compare("lt", field, value) }

// Lte holds when the field is the value or under it.
func Lte(field string, value any) Condition { return compare("lte", field, value) }

// Empty holds when the field has no value.
func Empty(field string) Condition { return compare("empty", field) }

// And holds when every condition does.
func And(all ...Condition) Condition { return join("and", all) }

// Or holds when one of the conditions does.
func Or(any ...Condition) Condition { return join("or", any) }

// Not holds when c doesn't.
func Not(c Condition) Condition { return join("not", []Condition{c}) }

// Spec is the condition as the panel reads it.
func (c Condition) Spec() spec.Condition { return clone(c.spec) }

func compare(op, field string, values ...any) Condition {
	return Condition{spec.Condition{Op: op, Field: field, Values: slices.Clone(values)}}
}

func join(op string, of []Condition) Condition {
	out := spec.Condition{Op: op}
	for _, c := range of {
		out.Of = append(out.Of, c.Spec())
	}

	return Condition{out}
}

func clone(c spec.Condition) spec.Condition {
	c.Values = slices.Clone(c.Values)
	c.Texts = slices.Clone(c.Texts)
	c.Of = slices.Clone(c.Of)
	for i := range c.Of {
		c.Of[i] = clone(c.Of[i])
	}

	return c
}
