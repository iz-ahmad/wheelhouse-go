package records

import (
	"context"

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

func matching[T any](ctx context.Context, b *model.Builder[T], matches []Match) *model.Builder[T] {
	dialect := db.From(ctx).Dialect()
	for _, m := range matches {
		if m.In != nil {
			b = b.WhereIn(m.Column, m.In)
		}
		for _, bound := range []struct {
			operator string
			value    any
		}{{">=", m.From}, {"<=", m.To}, {"<", m.Before}} {
			if bound.value == nil {
				continue
			}
			// PostgreSQL refuses a number outside a smaller column's type, and
			// still uses the index when it is compared as a bigint.
			if _, whole := bound.value.(int64); whole && dialect == db.Postgres {
				b = b.WhereRaw(dialect.Quote(m.Column)+" "+bound.operator+" cast(? as bigint)", bound.value)

				continue
			}
			b = b.Where(m.Column, bound.operator, bound.value)
		}
	}

	return b
}
