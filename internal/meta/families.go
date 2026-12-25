package meta

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
)

// Family is the kind of value a column holds.
type Family string

const (
	Text     Family = "text"
	Enum     Family = "enum"
	Number   Family = "number"
	Decimal  Family = "decimal"
	Boolean  Family = "boolean"
	Date     Family = "date"
	DateTime Family = "datetime"
	Other    Family = "other"
)

// FamilyOf is the family of what t holds.
func FamilyOf(t reflect.Type) Family {
	t = ValueType(t)
	switch t {
	case reflect.TypeFor[numeric.Decimal]():
		return Decimal
	case reflect.TypeFor[date.Date]():
		return Date
	case reflect.TypeFor[time.Time]():
		return DateTime
	case reflect.TypeFor[string]():
		return Text
	}

	switch t.Kind() {
	case reflect.String:
		return Enum
	case reflect.Bool:
		return Boolean
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return Number
	default:
		return Other
	}
}

// ValueType looks through a pointer and the database/sql null types.
func ValueType(t reflect.Type) reflect.Type {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// sql.NullString and friends keep the value in their first field.
	if t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null") && t.Kind() == reflect.Struct {
		return t.Field(0).Type
	}

	return t
}

// A secret column can never be shown, so a name goes here only when a column
// called it is hardly ever anything else.
var (
	secretWords = regexp.MustCompile(`(^|_)(passwords?|passwd|pwd|passphrases?|passcodes?|pin_hash|secrets?|tokens?|api_?(tokens?|secrets?)|otps?|totp|cvvs?|cvcs?|credentials?|` +
		`(one_time|verification|two_factor|2fa|mfa|reset|recovery|backup)_codes?|(api|secret|private|access|signing|encryption|auth|client)_?keys?)(_|$)|(^|_)pin$`)
	// A number with such a name is a secret too, unlike a count or a date.
	secretNumbers = regexp.MustCompile(`(^|_)(pin|otps?|totp|cvvs?|cvcs?|(otp|one_time|verification|two_factor|2fa|mfa|reset|recovery|backup)_codes?)$`)
)

func secret(t reflect.Type, family Family, names ...string) bool {
	bare := t
	if bare.Kind() == reflect.Pointer {
		bare = bare.Elem()
	}
	if bare.PkgPath() == "go.laravel.com/crypt" && strings.HasPrefix(bare.Name(), "Encrypted[") {
		return true
	}
	switch family {
	case Text, Enum, Other:
		return slices.ContainsFunc(names, secretWords.MatchString)
	case Number:
		return slices.ContainsFunc(names, secretNumbers.MatchString)
	default:
		return false
	}
}

// A json:"-" tag, on the field or on a struct around it, means the
// application never sends it.
func hidden(t reflect.Type, index []int) bool {
	for i := range index {
		if t.FieldByIndex(index[:i+1]).Tag.Get("json") == "-" {
			return true
		}
	}

	return false
}

// Money returns the two columns of an embedded struct with an integer Amount
// and a Currency, named by their prefix.
func (m *Model) Money(name string) (amount, currency Column, ok bool) {
	amount, a := m.Column(name + "_amount")
	currency, c := m.Column(name + "_currency")
	switch {
	case !a || !c || len(amount.Index) < 2 || !slices.Equal(amount.Index[:len(amount.Index)-1], currency.Index[:len(currency.Index)-1]):
	case !strings.HasSuffix(amount.Field, ".Amount") || !strings.HasSuffix(currency.Field, ".Currency"):
	case !integer(amount.Type) || currency.Family != Text && currency.Family != Enum:
	default:
		return amount, currency, true
	}

	return Column{}, Column{}, false
}

func integer(t reflect.Type) bool {
	kind := ValueType(t).Kind()

	return kind >= reflect.Int && kind <= reflect.Uint64
}

// Title is the column that names a record to a person.
func (m *Model) Title() Column {
	for _, name := range []string{"name", "title", "email"} {
		if c, ok := m.Column(name); ok && !c.Secret && !c.Hidden && c.Family != Other {
			return c
		}
	}

	return m.Key
}

// The names of a field and of the structs around it, as columns would be.
func fieldNames(t reflect.Type, index []int) []string {
	var names []string
	for i := range index {
		names = append(names, db.ColumnName(t.FieldByIndex(index[:i+1]).Name))
	}

	return names
}
