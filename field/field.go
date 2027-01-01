// Package field describes the inputs of a form:
//
//	func (Posts) Form() layout.Node {
//		return layout.Stack(
//			field.Text("title").Required().Max(160),
//			field.Select("status").Options(models.Statuses...),
//		)
//	}
//
// A field is named by the model's database column, by a money struct's prefix,
// or by a belongs_to or many-to-many relationship. Every method returns a changed copy.
package field

import (
	"maps"
	"slices"

	"go.laravel.com/validation"

	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Field is one input of a form.
type Field struct{ spec spec.Field }

func of(kind spec.FieldKind, name string) Field {
	return Field{spec.Field{Name: name, Kind: kind}}
}

// Text is one line of text.
func Text(name string) Field { return of(spec.TextField, name) }

// Textarea is longer text.
func Textarea(name string) Field { return of(spec.TextareaField, name) }

// Email is an email address.
func Email(name string) Field { return of(spec.EmailField, name) }

// Number is an integer or a float.
func Number(name string) Field { return of(spec.NumberField, name) }

// Decimal is a numeric.Decimal, kept to the last digit.
func Decimal(name string) Field { return of(spec.DecimalField, name) }

// Money is an amount with its currency.
func Money(name string) Field { return of(spec.MoneyField, name) }

// Select chooses one of a few values.
func Select(name string) Field { return of(spec.SelectField, name) }

// Toggle is yes or no.
func Toggle(name string) Field { return of(spec.ToggleField, name) }

// Date is a calendar date.
func Date(name string) Field { return of(spec.DateField, name) }

// DateTime is a moment, entered in the reader's time zone.
func DateTime(name string) Field { return of(spec.DateTimeField, name) }

// BelongsTo picks the related record of a belongs_to relationship.
func BelongsTo(name string) Field { return of(spec.BelongsField, name) }

// BelongsToMany picks the records of a many-to-many relationship. Saving the
// form attaches the ones added and detaches the ones removed; a record the
// user may not see stays linked.
func BelongsToMany(name string) Field { return of(spec.BelongsToManyField, name) }

// MorphTo picks the record a morph_to relationship points at, of any model
// that implements its interface and has a resource.
func MorphTo(name string) Field { return of(spec.MorphField, name) }

// Label replaces the name derived from the column.
func (f Field) Label(label string) Field {
	f.spec.Label = label

	return f
}

// Help explains the field below its input.
func (f Field) Help(help string) Field {
	f.spec.Help = help

	return f
}

// Placeholder shows in the input while it is empty.
func (f Field) Placeholder(text string) Field {
	f.spec.Placeholder = text

	return f
}

// Required refuses an empty value.
func (f Field) Required() Field {
	f.spec.Required = true

	return f
}

// Min is the fewest characters of a text, or the smallest number.
func (f Field) Min(limit float64) Field {
	f.spec.Min = &limit

	return f
}

// Max is the most characters of a text, or the largest number.
func (f Field) Max(limit float64) Field {
	f.spec.Max = &limit

	return f
}

// Regex refuses text that doesn't match the pattern, with the message.
func (f Field) Regex(pattern, message string) Field {
	f.spec.Pattern, f.spec.PatternMessage = pattern, message

	return f
}

// Unique refuses a value another record has.
func (f Field) Unique() Field {
	f.spec.Unique = true

	return f
}

// Default is what a new record's form starts with.
func (f Field) Default(value any) Field {
	f.spec.Default = value

	return f
}

// Options adds values to choose from.
func (f Field) Options[V comparable](values ...V) Field {
	options := slices.Clone(f.spec.Options)
	for _, value := range values {
		options = append(options, value)
	}
	f.spec.Options = options

	return f
}

// Labels names the options.
func (f Field) Labels(labels map[any]string) Field {
	f.spec.Labels = maps.Clone(labels)

	return f
}

// Currency is the code of an amount that has no currency of its own, or the
// codes a money struct's can be chosen from.
func (f Field) Currency(codes ...string) Field {
	f.spec.Currencies = slices.Clone(codes)

	return f
}

// Cents stores the amount as number.Cents reads it: hundredths, or whole units
// for a currency without minor units.
func (f Field) Cents() Field {
	f.spec.Cents = true

	return f
}

// ReadOnly shows the value and never writes it.
func (f Field) ReadOnly() Field {
	f.spec.ReadOnly = true

	return f
}

// OnlyOnCreate leaves the field out of the edit form.
func (f Field) OnlyOnCreate() Field {
	f.spec.OnlyOnCreate = true

	return f
}

// VisibleWhen shows the field only while the condition holds. A hidden field is
// neither checked nor written.
func (f Field) VisibleWhen(c cond.Condition) Field {
	when := c.Spec()
	f.spec.VisibleWhen = &when

	return f
}

// Rules adds validation rules, the framework's or your own.
func (f Field) Rules(rules ...validation.Rule) Field {
	f.spec.Rules = append(slices.Clone(f.spec.Rules), rules...)

	return f
}

// Spec is the field as the panel reads it.
func (f Field) Spec() spec.Field { return f.spec.Clone() }

// Node places the field in a layout.
func (f Field) Node() spec.Node {
	field := f.spec.Clone()

	return spec.Node{Kind: "field", Field: &field}
}
