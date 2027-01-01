// Package relation describes the tables of related records on a record's page:
//
//	func (Projects) Relations() []relation.Relation {
//		return []relation.Relation{
//			relation.Of("environments"),
//			relation.Of("deployments").Label("History"),
//		}
//	}
//
// A relation is named as the model's relationship is. Without a Relations method
// a resource gets a table for each relationship of many whose model has a
// resource, and an empty list gets none. Every method returns a changed copy.
package relation

import (
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Relation is one table of related records.
type Relation struct{ spec spec.Relation }

// Of is the table of the relationship called name.
func Of(name string) Relation { return Relation{spec.Relation{Name: name}} }

// Label replaces the name derived from the relationship.
func (r Relation) Label(label string) Relation {
	r.spec.Label = label

	return r
}

// ReadOnly leaves out creating and linking records through the table. What the
// related resource allows on a record stays as it is.
func (r Relation) ReadOnly() Relation {
	r.spec.ReadOnly = true

	return r
}

// Pivot sets the inputs for the join row of a many-to-many relationship, in
// place of one for each of its columns.
func (r Relation) Pivot(fields ...field.Field) Relation {
	r.spec.Pivot = nil
	for _, f := range fields {
		r.spec.Pivot = append(r.spec.Pivot, f.Spec())
	}

	return r
}

// Spec returns what the panel reads. Its type is internal: applications have no
// use for it.
func (r Relation) Spec() spec.Relation {
	out := r.spec
	out.Pivot = slices.Clone(r.spec.Pivot)

	return out
}
