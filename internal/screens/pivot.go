package screens

import (
	"fmt"
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// pivotPrefix tells a join row's column from the related record's.
const pivotPrefix = "pivot."

// pivot ties the form of a relationship's join row, written or derived from
// its struct, and the columns that show it. It is a screen with no records of
// its own.
func (b builder) pivot(r meta.Relation, link meta.Link, written []spec.Field, related *Screen) (*Screen, error) {
	if link.Join.Row == nil {
		return nil, fmt.Errorf("%s: Pivot needs the relationship's type to have a struct field tagged model:\"join\"", r.Name)
	}
	row, err := meta.Row(link.Join.Row)
	if err != nil {
		return nil, err
	}
	own := joinColumns(link)
	if written == nil {
		for _, f := range derivedFields(row, nil, nil) {
			if slices.Contains(own, f.Spec().Name) {
				written = append(written, f.Spec())
			}
		}
	}

	on := b
	on.model, on.prefix = row, fmt.Sprintf("Relations: %q: Pivot: ", r.Name)
	form := &Form{Root: spec.Node{Kind: "stack"}}
	var inputs []*spec.Field
	taken := map[string]bool{}
	for _, f := range written {
		switch {
		case f.Kind == spec.BelongsField || f.Kind == spec.BelongsToManyField || f.Kind == spec.MorphField:
			on.add(call(f)+" can't be used for a join row.", "Remove it.")

			continue
		case f.Unique:
			on.add(call(f)+" has Unique, which a join row can't check.", "Remove it.")

			continue
		case f.Name == link.Remote || f.Name == link.Join.Column || link.Morph != nil && f.Name == link.Morph.Column:
			on.add(fmt.Sprintf("%s is written by the join table itself.", call(f)), "Remove it.")

			continue
		}
		tied, ok := on.tieField(f, nil)
		if !ok {
			continue
		}
		if taken[tied.Column.Name] {
			on.add(fmt.Sprintf("%q is used twice.", tied.Name), "Remove one.")

			continue
		}
		taken[tied.Column.Name] = true
		inputs = append(inputs, &tied.Field)
		form.Fields = append(form.Fields, tied)
	}
	if len(form.Fields) == 0 {
		return nil, nil
	}
	on.conditions(form, inputs)
	for _, f := range form.Fields {
		form.Root.Children = append(form.Root.Children, spec.Node{Kind: "field", Field: &f.Field})
	}

	pivot := &Screen{Model: row, Form: form, Singular: related.Singular}
	for _, f := range form.Fields {
		shown := of(row, f.Column.Name, f.Column)
		switch {
		case f.Currency != nil:
			shown = column.Money(f.Name)
		case f.Labels != nil:
			shown = column.Badge(f.Column.Name)
		}
		tied, ok := on.tie("Pivot", shown.Spec())
		if !ok {
			continue
		}
		tied.Label, tied.Name, tied.Labels = f.Label, pivotPrefix+f.Name, f.Labels
		pivot.Columns = append(pivot.Columns, tied)
	}
	matchColumns(pivot, form)
	for _, creating := range []bool{true, false} {
		checks, err := pivot.inputs(form, creating)
		if err != nil {
			return nil, fmt.Errorf("%s: Pivot: %s", r.Name, reason(err))
		}
		if creating {
			form.create = checks
		} else {
			form.update = checks
		}
	}

	return pivot, nil
}
