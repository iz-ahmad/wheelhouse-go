package screens

import (
	"fmt"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/layout"
)

// Detail is a resource's page to read a record on. Columns are in reading
// order, and Root has them where they are shown.
type Detail struct {
	Root    spec.Node
	Columns []Column
}

type detailed interface{ Detail() layout.Node }

// The kind of column that shows what a kind of field edits.
var columnFor = map[spec.FieldKind]spec.Kind{
	spec.TextField: spec.Text, spec.TextareaField: spec.Text, spec.EmailField: spec.Text, spec.BelongsField: spec.Text, spec.BelongsToManyField: spec.Text,
	spec.MorphField:  spec.Text,
	spec.NumberField: spec.Number, spec.DecimalField: spec.Decimal, spec.MoneyField: spec.Money,
	spec.SelectField: spec.Badge, spec.ToggleField: spec.Boolean, spec.DateField: spec.Date, spec.DateTimeField: spec.DateTime,
}

// detail ties the resource's Detail to the model, as a list's columns are.
func (b builder) detail(s *Screen, built []*Screen) {
	written, ok := b.resource.(detailed)
	if !ok {
		return
	}
	node := written.Detail()
	if node == nil {
		b.add("Detail: it returns nil.", "Return a layout, or remove the method.")

		return
	}
	if s.Policy != nil && !s.Policy.Has("view") {
		b.add("Detail: the policy has no View, so nobody could open it.", "Add View to the policy, or remove Detail.")
	}
	root := node.Node()
	var leaves []*spec.Node
	b.walk(&root, nil, onAPage, &leaves)
	if len(leaves) == 0 {
		b.add("Detail: it has no columns.", "Add one, or remove the method.")

		return
	}

	detail := &Detail{Root: root}
	seen := map[string]bool{}
	for _, leaf := range leaves {
		if f := leaf.Field; f != nil {
			b.add(fmt.Sprintf("Detail: it holds %s.", call(*f)),
				fmt.Sprintf("Use column.%s there. The form has the fields.", constructor(columnFor[f.Kind])))

			continue
		}
		c := *leaf.Column
		if seen[c.Name] {
			b.add(fmt.Sprintf("Detail: %q is used twice.", c.Name), "Remove one.")

			continue
		}
		seen[c.Name] = true
		if tied, ok := b.tie("Detail", b.withoutListOptions(c)); ok {
			detail.Columns = append(detail.Columns, tied)
		}
	}
	b.relate("Detail", detail.Columns, built)
	if s.Form != nil {
		b.units("Detail", "Detail", detail.Columns, s.Form)
	}
	b.edits(s, "Detail", detail.Columns, false)
	s.Detail = detail
}

// withoutListOptions refuses what only means something in a list.
func (b builder) withoutListOptions(c spec.Column) spec.Column {
	call := fmt.Sprintf("column.%s(%q)", constructor(c.Kind), c.Name)
	for _, option := range []struct {
		name  string
		given bool
	}{{"Sortable", c.Sortable}, {"Searchable", c.Searchable}, {"HiddenByDefault", c.Hidden}} {
		if option.given {
			b.add(fmt.Sprintf("Detail: %s is %s, which is for a list.", call, option.name), "Remove "+option.name+".")
		}
	}
	for _, total := range c.Totals {
		b.add(fmt.Sprintf("Detail: %s has %s, which is for a list.", call, words(total)), "Remove "+words(total)+".")
	}
	c.Sortable, c.Searchable, c.Hidden, c.Totals = false, false, false, nil

	return c
}
