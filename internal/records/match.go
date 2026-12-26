package records

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Match keeps the records whose column is one of In, or lies in a range. A
// column is the model's own, never text from a request.
type Match struct {
	Column string
	In     []any
	// From and To are inclusive, Before is exclusive. Those of an integer
	// column are int64.
	From, To, Before any
}

// Raw conditions name the table, which a scope may have joined to others.
func matching[T any](ctx context.Context, b *model.Builder[T], table string, matches []Match) *model.Builder[T] {
	dialect := db.From(ctx).Dialect()
	for _, m := range matches {
		column := dialect.Quote(table + "." + m.Column)
		switch {
		case m.In == nil:
		// PostgreSQL refuses a number outside a smaller column's type, and
		// still uses the index when it is compared as a bigint.
		case dialect == db.Postgres && whole(m.In...):
			marks := strings.Repeat(", cast(? as bigint)", len(m.In))[2:]
			b = b.WhereRaw(column+" in ("+marks+")", m.In...)
		default:
			b = b.WhereIn(m.Column, m.In)
		}
		for _, bound := range []struct {
			operator string
			value    any
		}{{">=", m.From}, {"<=", m.To}, {"<", m.Before}} {
			if bound.value == nil {
				continue
			}
			if dialect == db.Postgres && whole(bound.value) {
				b = b.WhereRaw(column+" "+bound.operator+" cast(? as bigint)", bound.value)

				continue
			}
			b = b.Where(m.Column, bound.operator, bound.value)
		}
	}

	return b
}

// Whether there are values and each is an int64.
func whole(values ...any) bool {
	for _, value := range values {
		if _, ok := value.(int64); !ok {
			return false
		}
	}

	return len(values) > 0
}
