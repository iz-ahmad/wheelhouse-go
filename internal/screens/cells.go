package screens

import (
	"context"
	"database/sql/driver"
	"encoding"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// How much of a text a list shows.
const longestText = 300

// Such as live or out_of_stock, which read better as words.
var snakeCase = regexp.MustCompile(`^([a-z]+|[a-z0-9]+(_[a-z0-9]+)+)$`)

// cell turns a record's field into what a column shows, with a text cut to
// longest characters, or whole for zero. An invalid record is a related one
// that doesn't exist or isn't the user's to see.
func cell(ctx context.Context, c Column, record reflect.Value, longest int) Cell {
	if !record.IsValid() {
		return Cell{}
	}
	value, ok := plain(fieldOf(record, c.Field.Index))
	if !ok {
		return Cell{}
	}

	if c.Display != nil {
		shown := value
		// A money struct is shown whole, so that the currency is there.
		if c.Currency != nil {
			shown = fieldOf(record, c.Field.Index[:len(c.Field.Index)-1])
		}

		return Cell{Value: text(c.Display(ctx, shown.Interface()), longest)}
	}

	written := format(c.Kind, value)
	out := Cell{Value: &written}
	switch c.Kind {
	case spec.Text:
		out.Value = text(written, longest)
	case spec.Badge:
		out.Value = text(written, longest)
		out.Tone = named(c.Tones, written)
		out.Label, out.Translate = said(c.Labels, written, *out.Value)
	case spec.Money, spec.Decimal:
		out.Currency = c.Column.Currency
		if c.Currency != nil {
			if code, ok := plain(fieldOf(record, c.Currency.Index)); ok {
				out.Currency = format("", code)
			}
		}
		if c.Cents {
			decimals := currency.Decimals(out.Currency, true)
			out.Decimals = &decimals
		}
	}

	return out
}

// What a value of a few is called: its label, or itself in words. translate
// says the text is the panel's to translate.
func said(labels map[any]string, value, shown string) (label string, translate bool) {
	if label = named(labels, value); label != "" {
		return label, true
	}
	if snakeCase.MatchString(shown) {
		return words(shown), true
	}

	return shown, false
}

// A key of Labels or Tones may be the value's own type or its plain form.
func named(names map[any]string, value string) string {
	for key, name := range names {
		if v, ok := plain(reflect.ValueOf(key)); ok && format("", v) == value {
			return name
		}
	}

	return ""
}

func text(s string, longest int) *string {
	if runes := []rune(s); longest > 0 && len(runes) > longest {
		s = string(runes[:longest]) + "…"
	}

	return &s
}

// fieldOf is invalid behind a nil embedded pointer.
func fieldOf(record reflect.Value, index []int) reflect.Value {
	v, err := record.FieldByIndexErr(index)
	if err != nil {
		return reflect.Value{}
	}

	return v
}

// plain looks through pointers and the database/sql null types. It reports
// false when there is no value.
func plain(v reflect.Value) (reflect.Value, bool) {
	for v.IsValid() && v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() {
		return v, false
	}
	if t := v.Type(); t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null") && t.Kind() == reflect.Struct {
		if !v.FieldByName("Valid").Bool() {
			return v, false
		}

		return v.Field(0), true
	}

	return v, true
}

// format writes a value without losing any of it.
func format(kind spec.Kind, v reflect.Value) string {
	switch value := v.Interface().(type) {
	case time.Time:
		if kind == spec.Date {
			return value.UTC().Format(time.DateOnly)
		}

		return value.UTC().Format(time.RFC3339)
	case date.Date:
		return value.String()
	case numeric.Decimal:
		return value.String()
	case encoding.TextMarshaler:
		if written, err := value.MarshalText(); err == nil {
			return string(written)
		}
	case driver.Valuer:
		if stored, err := value.Value(); err == nil && stored != nil {
			if bytes, ok := stored.([]byte); ok {
				return string(bytes)
			}

			return format(kind, reflect.ValueOf(stored))
		}
	}

	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(v.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'f', -1, v.Type().Bits())
	default:
		return fmt.Sprint(v.Interface())
	}
}

// Text is a field of record as a list would write it, or empty.
func Text(record reflect.Value, field meta.Column) string {
	value, ok := plain(fieldOf(record, field.Index))
	if !ok {
		return ""
	}

	return format("", value)
}
