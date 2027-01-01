package screens

import (
	"context"
	"reflect"
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// FieldKind is how a field of the advanced filter is compared.
type FieldKind string

const (
	textKind        FieldKind = "text"
	selectKind      FieldKind = "select"
	booleanKind     FieldKind = "boolean"
	belongsToKind   FieldKind = "belongs_to"
	dateRangeKind   FieldKind = "date_range"
	numberRangeKind FieldKind = "number_range"
	relatedKind     FieldKind = "related"
)

var operators = map[FieldKind][]string{
	textKind:        {"contains", "lacks", "starts", "ends", "is", "is_not"},
	selectKind:      {"any_of", "none_of"},
	booleanKind:     {"is"},
	belongsToKind:   {"any_of", "none_of"},
	dateRangeKind:   {"between", "outside"},
	numberRangeKind: {"between", "outside"},
	relatedKind:     {"count"},
}

// Condition is a field of the advanced filter.
type Condition struct {
	// Filter ties the field to the model as a list's filter is tied. A related
	// field has its Name, Label and Related only.
	Filter
	Kind FieldKind
	// Empty offers "empty" and "filled".
	Empty bool
	// ForeignKey is the related model's column, and Local this model's, for a
	// related field.
	ForeignKey, Local string
}

// Operators are the comparisons the field takes.
func (c Condition) Operators() []string {
	out := slices.Clone(operators[c.Kind])
	if c.Empty {
		out = append(out, "empty", "filled")
	}

	return out
}

// advanced lists the fields of the advanced filter: each filter, then each
// column that has none, then each relationship whose records can be counted.
func (b builder) advanced(s *Screen, built []*Screen) {
	if m, ok := b.resource.(described); ok && m.Meta().NoAdvancedFilter {
		return
	}
	seen := map[string]bool{}
	add := func(c Condition) {
		if !seen[c.Name] {
			seen[c.Name] = true
			s.Conditions = append(s.Conditions, c)
		}
	}
	for _, f := range s.Filters {
		add(b.filterCondition(f))
	}
	for _, c := range s.Columns {
		if condition, ok := b.columnCondition(c, built); ok {
			add(condition)
		}
	}
	for _, r := range b.model.Relations {
		if condition, ok := b.relatedCondition(r, built); ok {
			add(condition)
		}
	}
}

// masked is whether a column of the field, or of the relationship, has Display.
func masked(columns []Column, name string) bool {
	return slices.ContainsFunc(columns, func(c Column) bool {
		return c.Display != nil && (c.Name == name || c.Relation != nil && c.Relation.Name == name)
	})
}

func (b builder) filterCondition(f Filter) Condition {
	empty := f.Column.Nullable || f.Currency != nil && f.Currency.Nullable

	return Condition{Filter: f, Kind: FieldKind(f.Kind), Empty: empty}
}

// A column the application masks with Display is left out: matching it would
// tell what the mask hides.
func (b builder) columnCondition(shown Column, built []*Screen) (Condition, bool) {
	// A relationship kept on the related side is counted, not picked.
	if shown.Display != nil || shown.Reach != nil || shown.TypeColumn != nil {
		return Condition{}, false
	}
	if shown.Relation != nil {
		return b.relationCondition(*shown.Relation, built)
	}

	field := shown.Field
	tied := Filter{Filter: spec.Filter{Name: shown.Name, Label: shown.Label}, Column: field}
	kind := FieldKind("")
	switch {
	case shown.Currency != nil:
		// A money struct holds several currencies, which don't compare.
		return Condition{}, false
	case shown.Kind == spec.Money:
		if shown.Column.Currency != "" {
			kind, tied.Filter.Currency, tied.Cents = numberRangeKind, shown.Column.Currency, shown.Cents
		}
	case field.Family == meta.Boolean:
		kind = booleanKind
	case field.Family == meta.Date || field.Family == meta.DateTime:
		kind = dateRangeKind
	case field.Family == meta.Text || field.Family == meta.Enum || field.Family == meta.Number:
		switch values := knownValues(field, shown, spec.Filter{}); {
		case len(values) > 0:
			kind, tied.Options, tied.Labels = selectKind, converted(field, values), shown.Labels
		case field.Family == meta.Number:
			kind = numberRangeKind
		case field.Family == meta.Text && !uuidColumn(b.model, field):
			kind = textKind
		}
	case field.Family == meta.Decimal:
		kind = numberRangeKind
	}
	if kind == "" {
		return Condition{}, false
	}
	if kind != textKind {
		tied.Kind = spec.FilterKind(kind)
	}

	return Condition{Filter: tied, Kind: kind, Empty: kind == textKind || field.Nullable}, true
}

// relationCondition is the picker of a related column's relationship, where the
// panel has a resource whose policy decides what can be picked.
func (b builder) relationCondition(r meta.Relation, built []*Screen) (Condition, bool) {
	key, ok := b.model.Column(r.ForeignKey)
	related := screenOf(r.Related, built)
	if !ok || key.Secret || related == nil {
		return Condition{}, false
	}
	tied := Filter{
		Filter: spec.Filter{Name: r.Name, Label: words(r.Name), Kind: spec.BelongsToFilter},
		Column: key, Relation: &r, Related: related,
	}

	return Condition{Filter: tied, Kind: belongsToKind, Empty: key.Nullable}, true
}

func (b builder) relatedCondition(r meta.Relation, built []*Screen) (Condition, bool) {
	if r.Kind != meta.HasOne && r.Kind != meta.HasMany || r.Hidden {
		return Condition{}, false
	}
	related := screenOf(r.Related, built)
	if related == nil {
		return Condition{}, false
	}
	foreign, there := related.Model.Column(r.ForeignKey)
	local, here := b.model.Column(r.LocalKey)
	if !there || !here || foreign.Secret || local.Secret {
		return Condition{}, false
	}
	tied := Filter{Filter: spec.Filter{Name: r.Name, Label: words(r.Name)}, Related: related}

	return Condition{Filter: tied, Kind: relatedKind, ForeignKey: foreign.Name, Local: local.Name}, true
}

// The first resource of a model decides who sees its records.
func screenOf(model reflect.Type, built []*Screen) *Screen {
	at := slices.IndexFunc(built, func(s *Screen) bool { return s.Model.Type == model })
	if at < 0 {
		return nil
	}

	return built[at]
}

// OfferedConditions are the fields the user in ctx may use: not those of a
// resource that is refused to them.
func (s *Screen) OfferedConditions(ctx context.Context) ([]Condition, error) {
	var out []Condition
	for _, c := range s.Conditions {
		if c.Related != nil {
			seen, err := allowed(c.Related.MayViewAny(ctx))
			if err != nil {
				return nil, err
			}
			if !seen {
				continue
			}
		}
		out = append(out, c)
	}

	return out, nil
}
