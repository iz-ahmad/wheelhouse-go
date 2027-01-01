package screens

import (
	"reflect"
	"slices"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/layout"
)

// derivedFields is what a model with no written form offers: the title first,
// then the rest as the struct has them. table is the written table, if any,
// which says how amounts are read.
func derivedFields(model *meta.Model, related func(reflect.Type) *Screen, table []Column) []field.Field {
	title := model.Title()
	columns := slices.Clone(model.Columns)
	slices.SortStableFunc(columns, func(a, b meta.Column) int {
		switch title.Name {
		case a.Name:
			return -1
		case b.Name:
			return 1
		default:
			return 0
		}
	})

	var fields []field.Field
	for _, c := range columns {
		if c.Name == model.Key.Name || c.Secret || c.Hidden || slices.Contains(systemColumns, c.Name) {
			continue
		}
		f, ok := derivedField(model, c, related, table)
		// A request names its values by field, so a name is used once.
		if !ok || slices.ContainsFunc(fields, func(other field.Field) bool { return other.Spec().Name == f.Spec().Name }) {
			continue
		}
		// A switch always has a value, so it isn't marked.
		if model.NeedsValue(c) && f.Spec().Kind != spec.ToggleField {
			f = f.Required()
		}
		fields = append(fields, f)
	}
	if related == nil {
		return fields
	}
	for _, r := range model.Relations {
		// A join row with columns of its own has a table instead.
		if r.Hidden || !manyToMany(r.Kind) || slices.ContainsFunc(fields, func(other field.Field) bool { return other.Spec().Name == r.Name }) {
			continue
		}
		link, err := meta.LinkOf(model, r.Name)
		if err != nil || link.Scope != "" || related(link.Related) == nil || len(joinColumns(link)) > 0 {
			continue
		}
		fields = append(fields, field.BelongsToMany(r.Name))
	}

	return fields
}

func derivedField(model *meta.Model, c meta.Column, related func(reflect.Type) *Screen, table []Column) (field.Field, bool) {
	if r, ok := morphOf(model, c.Name); ok {
		// One field for the two columns, where the type's column is.
		return field.MorphTo(r.Name), c.Name == r.Name+"_type" && !r.Hidden && related != nil && related(r.Related) != nil
	}
	// A key of another record can be of any type, so this comes first.
	for _, r := range model.Relations {
		if r.Kind == meta.BelongsTo && r.ForeignKey == c.Name {
			return field.BelongsTo(r.Name), !r.Hidden && related(r.Related) != nil
		}
	}
	if points(model, c) {
		return field.Field{}, false
	}
	for _, half := range []string{"_amount", "_currency"} {
		prefix, ok := strings.CutSuffix(c.Name, half)
		if !ok {
			continue
		}
		if _, _, money := model.Money(prefix); !money {
			continue
		}
		if _, shown := moneyOf(model, c); !shown || half == "_currency" {
			return field.Field{}, false
		}
		f := field.Money(prefix)
		if written, ok := amountIn(table, c.Name); ok && written.Cents {
			f = f.Cents()
		}

		return f, true
	}
	// An integer the list shows as money is typed as money, not as its minor
	// units.
	if written, ok := amountIn(table, c.Name); ok && c.Family == meta.Number && written.Column.Currency != "" {
		f := field.Money(c.Name).Currency(written.Column.Currency)
		if written.Cents {
			f = f.Cents()
		}

		return f, true
	}

	switch c.Family {
	case meta.Text:
		switch {
		case slices.Contains(longText, c.Name):
			return field.Textarea(c.Name), true
		case c.Name == "email" || strings.HasSuffix(c.Name, "_email"):
			return field.Email(c.Name).Max(255), true
		default:
			return field.Text(c.Name).Max(255), true
		}
	case meta.Enum:
		if len(optionsOf(c.Type)) == 0 {
			return field.Text(c.Name).Max(255), true
		}

		return field.Select(c.Name), true
	case meta.Number:
		return field.Number(c.Name), true
	case meta.Decimal:
		return field.Decimal(c.Name), true
	case meta.Boolean:
		return field.Toggle(c.Name), true
	case meta.Date:
		return field.Date(c.Name), true
	case meta.DateTime:
		return field.DateTime(c.Name), true
	default:
		return field.Field{}, false
	}
}

// Whether a column names another record: a relationship's key, an _id column,
// or the type beside one.
func points(model *meta.Model, c meta.Column) bool {
	key := func(name string) bool {
		return slices.ContainsFunc(model.Relations, func(r meta.Relation) bool { return r.Kind == meta.BelongsTo && r.ForeignKey == name })
	}
	if key(c.Name) || strings.HasSuffix(c.Name, "_id") {
		return true
	}
	prefix, typed := strings.CutSuffix(c.Name, "_type")
	if !typed {
		return false
	}
	_, paired := model.Column(prefix + "_id")

	return paired && !key(prefix+"_id")
}

// The written table's money column on a column of the model.
func amountIn(table []Column, name string) (Column, bool) {
	at := slices.IndexFunc(table, func(c Column) bool {
		return c.Kind == spec.Money && c.Relation == nil && c.Field.Name == name
	})
	if at < 0 {
		return Column{}, false
	}

	return table[at], true
}

// trimFields applies Except and Only, whose unknown names the table reports.
func (b builder) trimFields(fields []field.Field, except, only []string) []field.Field {
	named := func(name string) string {
		target := b.hides(name)
		if relation, _, dotted := strings.Cut(target, "."); dotted {
			return relation
		}

		return target
	}
	if len(only) > 0 {
		var picked []field.Field
		taken := map[string]bool{}
		for _, name := range only {
			target := named(name)
			at := slices.IndexFunc(fields, func(f field.Field) bool { return f.Spec().Name == target })
			if at >= 0 && !taken[target] {
				picked, taken[target] = append(picked, fields[at]), true
			}
		}
		fields = picked
	}
	for _, name := range except {
		target := named(name)
		fields = slices.DeleteFunc(fields, func(f field.Field) bool { return f.Spec().Name == target })
	}

	return fields
}

// arrange puts booleans, dates and selects beside the rest, which goes in two
// columns, with long text on rows of its own.
func arrange(fields []field.Field) layout.Node {
	var main, side, row []layout.Node
	flush := func() {
		switch {
		case len(row) == 1:
			main = append(main, row[0])
		case len(row) > 1:
			main = append(main, layout.Grid(2, row...))
		}
		row = nil
	}
	for _, f := range fields {
		switch f.Spec().Kind {
		case spec.ToggleField, spec.DateField, spec.DateTimeField, spec.SelectField:
			side = append(side, f)
		case spec.TextareaField, spec.BelongsToManyField:
			flush()
			main = append(main, f)
		default:
			row = append(row, f)
		}
	}
	flush()
	if len(side) > 0 {
		main = append(main, layout.Side(side...))
	}

	return layout.Stack(main...)
}

// Derived amount columns are read as the written form writes them.
func matchColumns(s *Screen, form *Form) {
	for _, f := range form.Fields {
		if f.Kind != spec.MoneyField {
			continue
		}
		for i, c := range s.Columns {
			switch {
			case c.Relation != nil || c.Field.Name != f.Column.Name:
			case c.Kind == spec.Money:
				s.Columns[i].Cents = f.Cents
			case c.Kind == spec.Number && f.Currency == nil && len(f.Currencies) == 1:
				s.Columns[i].Kind, s.Columns[i].Column.Currency, s.Columns[i].Cents = spec.Money, f.Currencies[0], f.Cents
			default:
				continue
			}
			// A table written out has no form to read this from.
			for j, d := range s.derivedTable {
				if d.Name == c.Name {
					s.derivedTable[j].Kind, s.derivedTable[j].Currency, s.derivedTable[j].Cents = s.Columns[i].Kind, s.Columns[i].Column.Currency, s.Columns[i].Cents
				}
			}
		}
	}
}
