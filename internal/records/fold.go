package records

import (
	"context"
	"reflect"
	"strings"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Folded reads the record whose column holds text, whatever its capitals, or
// nil. No scope applies: it is for commands, which act for no user.
func Folded[T any](ctx context.Context, column, text string) (*T, error) {
	m, err := meta.Of(reflect.TypeFor[T]())
	if err != nil {
		return nil, err
	}
	field, ok := m.Column(column)
	if !ok {
		return nil, nil
	}
	// Narrowed by the database, then compared here: LOWER() on the column would
	// need the database's own quoting and case rules.
	found, err := model.Query[T]().WhereContains(column, text).Get(ctx)
	if err != nil {
		return nil, err
	}
	for i := range found {
		value := reflect.Indirect(reflect.ValueOf(&found[i]).Elem().FieldByIndex(field.Index))
		if value.IsValid() && value.Kind() == reflect.String && strings.EqualFold(value.String(), text) {
			return &found[i], nil
		}
	}

	return nil, nil
}
