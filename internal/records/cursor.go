package records

import (
	"context"
	"database/sql/driver"
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"time"
	"unicode/utf8"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

const (
	longestCursor = 2000
	// The framework checks a cursor's columns but not which way they ran, so
	// ours says.
	orderMark = "_order"
	rowMark   = "_row"
)

func orderOf(q Query) string {
	if q.Desc {
		return "-" + q.Sort
	}

	return q.Sort
}

// readCursor is the zero cursor, the first page, for anything that isn't a
// cursor of this order. Only the panel's own are read: they are signed, so no
// value from a request reaches the database. rows are the list's own, for a
// cursor that names one.
func readCursor[T any](ctx context.Context, rows *model.Builder[T], described *meta.Model, q Query) (pagination.Cursor, error) {
	var none pagination.Cursor
	if q.Cursor == "" || len(q.Cursor) > longestCursor {
		return none, nil
	}
	text, err := crypt.DecryptString(ctx, q.Cursor)
	if errors.Is(err, crypt.ErrInvalidPayload) || errors.Is(err, crypt.ErrInvalidMAC) || errors.Is(err, crypt.ErrDecrypt) {
		return none, nil
	}
	if err != nil {
		return none, fmt.Errorf("wheelhouse: reading a cursor of %s: %w", described.Table, err)
	}
	cursor, err := pagination.ParseCursor(text)
	if err != nil || cursor.Values[orderMark] != orderOf(q) {
		return none, nil
	}
	if key, ok := cursor.Values[rowMark].(string); ok {
		return atRow(ctx, rows, described, q, key, cursor.Before)
	}
	return cursor, nil
}

// written reports whether a cursor reads the value back as it is.
func written(value any) bool {
	switch value := value.(type) {
	case string:
		return utf8.ValidString(value)
	case time.Time:
		return value.Year() >= 0 && value.Year() <= 9999
	}

	return true
}

// atRow is the cursor at the row with key, or the zero cursor once the list
// no longer has it.
func atRow[T any](ctx context.Context, rows *model.Builder[T], described *meta.Model, q Query, key string, before bool) (pagination.Cursor, error) {
	var none pagination.Cursor
	row, err := rows.Find(ctx, key)
	if errors.As(err, new(*db.NotFoundError)) {
		return none, nil
	}
	if err != nil {
		return none, fmt.Errorf("wheelhouse: finding the row of a cursor in %s: %w", described.Table, err)
	}

	record := reflect.ValueOf(&row).Elem()
	cursor := pagination.Cursor{Values: map[string]any{}, Before: before}
	for _, name := range distinct([]string{q.Sort, q.Key}) {
		c, _ := described.Column(name)
		value, err := held(record.FieldByIndex(c.Index))
		if err != nil {
			return none, fmt.Errorf("wheelhouse: reading %s of the row of a cursor in %s: %w", name, described.Table, err)
		}
		if value == nil {
			return none, nil
		}
		cursor.Values[described.Table+"."+name] = value
	}

	return cursor, nil
}

// plain is a number, word or yes/no as the database holds it. A type of its own
// that marshals itself would go into a cursor in words the framework refuses.
func plain(value any) any {
	switch v := reflect.ValueOf(value); {
	case v.Kind() == reflect.String:
		return v.String()
	case v.Kind() == reflect.Bool:
		return v.Bool()
	case v.CanInt():
		return v.Int()
	case v.CanUint():
		return v.Uint()
	case v.CanFloat():
		return v.Float()
	}

	return value
}

// held is a field's value as the framework's cursor holds it, nil for NULL.
func held(v reflect.Value) (any, error) {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, nil
		}
		v = v.Elem()
	}
	switch value := v.Interface().(type) {
	case time.Time:
		return value, nil
	case driver.Valuer:
		return value.Value()
	case encoding.TextMarshaler:
		if k := v.Kind(); k == reflect.Struct || k == reflect.Array || k == reflect.Slice {
			text, err := value.MarshalText()

			return string(text), err
		}
	}

	return plain(v.Interface()), nil
}

// writeCursor names the boundary row instead of holding its values when they
// wouldn't be read back, or would be too long for an address.
func writeCursor(ctx context.Context, cursor pagination.Cursor, described *meta.Model, q Query) (string, error) {
	if cursor.IsZero() {
		return "", nil
	}
	whole := true
	for column, value := range cursor.Values {
		cursor.Values[column] = plain(value)
		whole = whole && written(cursor.Values[column])
	}
	cursor.Values[orderMark] = orderOf(q)
	seal := func(c pagination.Cursor) (string, error) {
		sealed, err := crypt.EncryptString(ctx, c.String())
		if err != nil {
			return "", fmt.Errorf("wheelhouse: writing a cursor of %s: %w", described.Table, err)
		}

		return sealed, nil
	}
	if whole {
		if sealed, err := seal(cursor); err != nil || len(sealed) <= longestCursor {
			return sealed, err
		}
	}

	return seal(pagination.Cursor{Before: cursor.Before, Values: map[string]any{
		orderMark: orderOf(q), rowMark: fmt.Sprint(cursor.Values[described.Table+"."+q.Key]),
	}})
}

// after is the page of b, already in order, past or before q's cursor. rows
// are what b lists, unordered.
func after[T any](ctx context.Context, b *db.Query, rows *model.Builder[T], described *meta.Model, q Query) (Page, error) {
	cursor, err := readCursor(ctx, rows, described, q)
	if err != nil {
		return Page{}, err
	}
	at := q.Page
	at.Number, at.Cursor = 1, cursor
	page, err := b.CursorPaginate[T](ctx, at)
	if err != nil {
		return Page{}, err
	}

	out := Page{Records: pointers(page.Items()), More: page.HasMorePages()}
	if out.Previous, err = writeCursor(ctx, page.PreviousCursor(), described, q); err != nil {
		return Page{}, err
	}
	if out.Next, err = writeCursor(ctx, page.NextCursor(), described, q); err != nil {
		return Page{}, err
	}

	return out, nil
}
