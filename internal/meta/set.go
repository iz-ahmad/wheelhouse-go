package meta

import (
	"database/sql"
	"fmt"
	"reflect"
	"strings"
)

// FieldAt is the field of a record that holds the column, making the embedded
// structs on the way.
func FieldAt(record reflect.Value, column Column) reflect.Value {
	v := record
	for i, n := range column.Index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(n)
	}

	return v
}

// Set puts value in a model's field, whose type may be a pointer, a
// database/sql null type, a scanner or a type of the value's kind.
func Set(target, value reflect.Value) error {
	if target.Kind() == reflect.Pointer {
		target.Set(reflect.New(target.Type().Elem()))
		target = target.Elem()
	}
	t := target.Type()
	switch {
	case value.Type().AssignableTo(t):
		target.Set(value)
	case t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null"):
		target.FieldByName("Valid").SetBool(true)

		return Set(target.Field(0), value)
	// Go converts a number to text as the character with that code.
	case value.Type().ConvertibleTo(t) && (t.Kind() != reflect.String || value.Kind() == reflect.String):
		target.Set(value.Convert(t))
	default:
		scanner, ok := target.Addr().Interface().(sql.Scanner)
		if !ok {
			return fmt.Errorf("a %s can't hold a %s", t, value.Type())
		}

		return scanner.Scan(value.Interface())
	}

	return nil
}
