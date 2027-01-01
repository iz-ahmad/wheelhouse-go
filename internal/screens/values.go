package screens

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"time"

	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Value is a field's value as a form shows and sends it.
type Value struct {
	// Value is nil when the field is empty.
	Value *string
	// Label is the related record's title.
	Label string
	// Hidden says it points at a record this user may not see, so only its
	// key is sent.
	Hidden bool
	// Values are the keys a many-to-many field holds, among the records this
	// user may see, and Options names them. Over says there are too many to
	// change here.
	Values  []string
	Options []Option
	Over    bool
}

// A money struct's currency is a second input, beside the amount.
func currencyName(f Field) string { return f.Name + "_currency" }

// CurrencyInput is the name of the input for an amount's currency, or empty
// when it has none.
func (f Field) CurrencyInput() string {
	if f.Kind != spec.MoneyField || f.Currency == nil {
		return ""
	}

	return currencyName(f)
}

// Choice is one of a select's options.
type Choice struct {
	Value, Label string
	// Translate says the label is the panel's text.
	Translate bool
}

// Choices are what a select offers.
func (f Field) Choices() []Choice {
	var choices []Choice
	for _, value := range texts(f.Options) {
		label, translate := said(f.Labels, value, value)
		choices = append(choices, Choice{Value: value, Label: label, Translate: translate})
	}

	return choices
}

// Starts is what a new record's input holds, or nil for empty.
func (f Field) Starts() *string {
	if f.Default == nil {
		return nil
	}

	return canonical(plain(reflect.ValueOf(f.Default)))
}

// Values is what a record, a struct value, has for each input of the form.
func (s *Screen) Values(record reflect.Value) map[string]Value {
	values := map[string]Value{}
	if s.Form == nil {
		return values
	}
	for _, f := range s.Form.Fields {
		// A join table holds these: held reads them.
		if f.Links != nil {
			continue
		}
		if f.Targets != nil {
			values[f.Name] = f.morphValue(record)

			continue
		}
		if f.Kind != spec.MoneyField {
			values[f.Name] = Value{Value: canonical(plain(fieldOf(record, f.Column.Index)))}

			continue
		}
		code := f.only()
		if f.Currency != nil {
			written := canonical(plain(fieldOf(record, f.Currency.Index)))
			values[currencyName(f)] = Value{Value: written}
			code = deref(written)
		}
		value := Value{}
		if amount, ok := plain(fieldOf(record, f.Column.Index)); ok {
			text := units(format("", amount), currency.Decimals(code, f.Cents))
			value.Value = &text
		}
		values[f.Name] = value
	}

	return values
}

// The one currency of an amount that has no column for it.
func (f Field) only() string {
	if len(f.Currencies) == 1 {
		return f.Currencies[0]
	}

	return ""
}

// Text that reads back to the same value: a time keeps its fraction.
func canonical(v reflect.Value, ok bool) *string {
	if !ok {
		return nil
	}
	var text string
	if at, isTime := v.Interface().(time.Time); isTime {
		text = at.UTC().Format(time.RFC3339Nano)
	} else {
		text = format("", v)
	}

	return &text
}

// An amount in minor units, written in whole ones: 995 with 2 decimals is 9.95.
func units(minor string, decimals int) string {
	d, err := numeric.Parse(fmt.Sprintf("%se-%d", minor, decimals))
	if err != nil {
		return minor
	}

	return d.String()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// Version changes when a column of the form does, so that a save can tell
// whether the record was changed since it was read.
func (s *Screen) Version(record reflect.Value) string {
	hash := sha256.New()
	write := func(c meta.Column) {
		if value := canonical(plain(fieldOf(record, c.Index))); value != nil {
			hash.Write(fmt.Appendf(nil, "%d:%s", len(*value), *value))
		} else {
			hash.Write([]byte("-;"))
		}
	}
	var fields []Field
	if s.Form != nil {
		fields = s.Form.Fields
	}
	for _, f := range fields {
		if f.Links != nil {
			continue
		}
		write(f.Column)
		if f.TypeColumn != nil {
			write(*f.TypeColumn)
		}
		if f.Currency != nil {
			write(*f.Currency)
		}
	}

	return hex.EncodeToString(hash.Sum(nil))
}
