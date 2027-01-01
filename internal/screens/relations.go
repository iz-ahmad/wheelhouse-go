package screens

import (
	"fmt"
	"slices"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/relation"
)

// Table is the records a relationship reaches, listed on the parent's page with
// their own resource's columns and rules.
type Table struct {
	Name, Label string
	Link        meta.Link
	// Of is the related resource.
	Of *Screen
	// Creates and Links say what the kind of relationship and the resource
	// allow: a new record under the parent, and attaching one that exists.
	Creates, Links bool
	// Hidden are the related list's columns that only name the parent, and
	// Fixed the form's fields the panel fills in itself.
	Hidden, Fixed []string
}

// Table returns the table of the relationship called name.
func (s *Screen) Table(name string) (Table, bool) {
	i := slices.IndexFunc(s.Tables, func(t Table) bool { return t.Name == name })
	if i < 0 {
		return Table{}, false
	}

	return s.Tables[i], true
}

type relating interface {
	Relations() []relation.Relation
}

// tables needs every screen's form, to know what a new record still lacks.
func (b builder) tables(s *Screen, built []*Screen, builders []builder) {
	written, ok := b.resource.(relating)
	if !ok {
		if b.reported["Relations"] {
			return
		}
		for _, r := range b.model.Relations {
			if table, err := b.table(r, spec.Relation{Name: r.Name}, built, builders); err == nil && derivedTable(r, table) {
				s.Tables = append(s.Tables, table)
			}
		}

		return
	}

	named := map[string]bool{}
	for _, listed := range written.Relations() {
		asked := listed.Spec()
		r, known := b.model.Relation(asked.Name)
		switch {
		case !known:
			b.unknown("Relations", asked.Name, b.model.Type, "relationship", b.tabled())
		case named[r.Name]:
			b.add(fmt.Sprintf("Relations: %q is listed twice.", r.Name), "Remove one.")
		default:
			named[r.Name] = true
			table, err := b.table(r, asked, built, builders)
			if err != nil {
				b.add("Relations: "+reason(err)+".", "")

				continue
			}
			s.Tables = append(s.Tables, table)
		}
	}
}

// A many-to-many whose join row holds nothing is a field of the form, and an
// application names it to have a table as well.
func derivedTable(r meta.Relation, table Table) bool {
	return !r.Hidden && (table.Link.Join == nil || len(joinColumns(table.Link)) > 0)
}

// joinColumns are the join row's own: not its keys, nor what the framework
// keeps itself.
func joinColumns(link meta.Link) []string {
	if link.Join == nil || link.Join.Row == nil {
		return nil
	}
	kept := []string{link.Remote, link.Join.Column, "created_at", "updated_at"}
	if link.Morph != nil {
		kept = append(kept, link.Morph.Column)
	}
	var columns []string
	for _, f := range db.Fields(link.Join.Row) {
		if !slices.Contains(kept, f.Column) {
			columns = append(columns, f.Column)
		}
	}

	return columns
}

// The relationships a table can be made of.
func (b builder) tabled() []string {
	var names []string
	for _, r := range b.model.Relations {
		if r.Kind != meta.BelongsTo && r.Kind != meta.MorphTo {
			names = append(names, r.Name)
		}
	}

	return names
}

func (b builder) table(r meta.Relation, asked spec.Relation, built []*Screen, builders []builder) (Table, error) {
	link, err := meta.LinkOf(b.model, r.Name)
	if err != nil {
		return Table{}, err
	}
	if link.OfMany {
		return Table{}, fmt.Errorf("%s.%s picks one of many, so it has no table: show it as a column of the list", b.model.Type, r.Field)
	}
	at := slices.IndexFunc(built, func(other *Screen) bool { return other.Model.Type == link.Related })
	if at < 0 {
		return Table{}, fmt.Errorf("%s: %s has no resource, so no policy could apply: add one to Config.Resources", r.Name, link.Related)
	}
	if asked.Pivot != nil && link.Join == nil {
		return Table{}, fmt.Errorf("%s: Pivot is for a relationship with a join table", r.Name)
	}
	of := built[at]
	if _, ok := b.model.Column(link.Local); !ok {
		return Table{}, fmt.Errorf("%s: %s has no column %q", r.Name, b.model.Type, link.Local)
	}
	// The related table's own column, that a new record is given.
	var filled []string
	if link.Join == nil && link.Through == nil {
		filled = append(filled, link.Remote)
		if link.Morph != nil {
			filled = append(filled, link.Morph.Column)
		}
	}
	for _, column := range filled {
		if _, ok := of.Model.Column(column); !ok {
			return Table{}, fmt.Errorf("%s: %s has no column %q", r.Name, link.Related, column)
		}
	}

	table := Table{Name: r.Name, Label: asked.Label, Link: link, Of: of}
	if table.Label == "" {
		table.Label = words(r.Name)
	}
	table.Links = link.Join != nil && !asked.ReadOnly
	table.Creates = !asked.ReadOnly && len(filled) > 0 && link.Scope == "" &&
		of.Form != nil && builders[at].createOff(of.Form, !of.Written.Form, filled...) == ""
	for _, column := range of.Columns {
		switch {
		case column.Relation != nil:
			if column.Relation.Related == b.model.Type && slices.Contains(filled, column.Relation.ForeignKey) {
				table.Hidden = append(table.Hidden, column.Name)
			}
		case slices.Contains(filled, column.Field.Name):
			table.Hidden = append(table.Hidden, column.Name)
		}
	}
	if of.Form != nil {
		for _, f := range of.Form.Fields {
			if slices.Contains(filled, f.Column.Name) {
				table.Fixed = append(table.Fixed, f.Name)
			}
		}
	}

	return table, nil
}
