package screens

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// What each kind of input gives an action. A select's is its options' type, and
// a relationship's its foreign key's.
var inputKinds = map[spec.FieldKind]struct {
	t      reflect.Type
	family meta.Family
}{
	spec.TextField:     {reflect.TypeFor[string](), meta.Text},
	spec.TextareaField: {reflect.TypeFor[string](), meta.Text},
	spec.EmailField:    {reflect.TypeFor[string](), meta.Text},
	spec.NumberField:   {reflect.TypeFor[int64](), meta.Number},
	spec.DecimalField:  {reflect.TypeFor[numeric.Decimal](), meta.Decimal},
	spec.ToggleField:   {reflect.TypeFor[bool](), meta.Boolean},
	spec.DateField:     {reflect.TypeFor[date.Date](), meta.Date},
	spec.DateTimeField: {reflect.TypeFor[time.Time](), meta.DateTime},
}

// actionForm ties an action's fields, which have no columns behind them.
func (b builder) actionForm(s *Screen, node spec.Node, built []*Screen) *Form {
	root := node.Clone()
	inputs, fieldsOnly := b.fields(&root)
	switch {
	case !fieldsOnly:
		return nil
	case len(inputs) == 0:
		b.add("Form: it has no fields.", "Add one, or leave Form out.")

		return nil
	case len(inputs) > mostInputs:
		b.add(fmt.Sprintf("Form: it has %d fields, and %d is the most.", len(inputs), mostInputs), "Ask for less.")

		return nil
	}

	form := &Form{}
	named := map[string]bool{}
	for _, input := range inputs {
		if named[input.Name] {
			b.add(fmt.Sprintf("Form: two fields are named %q.", input.Name), "Rename one.")

			continue
		}
		named[input.Name] = true
		field, ok := b.tieInput(*input, built)
		if !ok {
			continue
		}
		*input = field.Field
		form.Fields = append(form.Fields, field)
	}
	if len(form.Fields) < len(inputs) {
		return nil
	}
	b.conditions(form, inputs)
	form.Root = root
	checks, err := s.inputs(form, true)
	if err != nil {
		b.add("Form: "+strings.TrimPrefix(err.Error(), "forms: ")+".", "")

		return nil
	}
	form.create = checks

	return form
}

func (b builder) tieInput(f spec.Field, built []*Screen) (Field, bool) {
	tied := Field{Field: f}
	source := call(f)
	none := func(what, fix string) (Field, bool) {
		b.add(fmt.Sprintf("Form: %s %s.", source, what), fix)

		return Field{}, false
	}
	switch {
	case f.Unique:
		return none("has Unique, which is for a record's form", "Remove it.")
	case f.ReadOnly:
		return none("has ReadOnly, which is for a record's form", "Remove it.")
	case f.OnlyOnCreate:
		return none("has OnlyOnCreate, which is for a record's form", "Remove it.")
	case f.Kind == spec.MoneyField:
		return none("can't be asked for yet", "Use field.Decimal.")
	case f.Kind == spec.BelongsToManyField || f.Kind == spec.MorphField:
		return none("is for a record's form", "Remove it.")
	}

	switch f.Kind {
	case spec.BelongsField:
		relation, related, ok := b.relation("Form", source, f.Name, built)
		if !ok {
			return Field{}, false
		}
		tied.Column, _ = b.model.Column(relation.ForeignKey)
		tied.Relation, tied.Related = &relation, related
		if tied.Label == "" {
			tied.Label = words(relation.Name)
		}
	case spec.SelectField:
		if len(f.Options) == 0 {
			return none("has nothing to choose from", "Add Options.")
		}
		t := reflect.TypeOf(f.Options[0])
		for _, option := range f.Options[1:] {
			if other := reflect.TypeOf(option); other != t {
				return none(fmt.Sprintf("has options of two types, %s and %s", t, other), "Give them one type.")
			}
		}
		family, ok := choosable(t)
		if !ok {
			return none(fmt.Sprintf("has options of %s", t), "Use strings, numbers or a type of them.")
		}
		tied.Column = meta.Column{Type: t, Family: family}
	default:
		kind := inputKinds[f.Kind]
		tied.Column = meta.Column{Type: kind.t, Family: kind.family}
	}
	// Nothing is required of an input but what its field says.
	tied.Column.Name, tied.Column.Field, tied.Column.Nullable, tied.Column.HasDefault = f.Name, f.Name, true, false
	if tied.Label == "" {
		tied.Label = words(f.Name)
	}
	b.fitOptions(source, &tied, false)

	return tied, true
}

func choosable(t reflect.Type) (meta.Family, bool) {
	if t == nil {
		return "", false
	}
	switch t.Kind() {
	case reflect.String:
		return meta.Text, true
	case reflect.Bool:
		return meta.Boolean, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return meta.Number, true
	default:
		return "", false
	}
}
