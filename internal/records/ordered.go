package records

import (
	"context"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// ordered sorts by q's column, with its key to break ties.
func ordered[T any](ctx context.Context, b *model.Builder[T], described *meta.Model, q Query) *model.Builder[T] {
	dialect := db.From(ctx).Dialect()
	for _, column := range distinct([]string{q.Sort, q.Key}) {
		// PostgreSQL alone sorts an empty value as the largest.
		c, _ := described.Column(column)
		switch {
		case dialect == db.Postgres && c.Nullable && q.Desc && !q.Cursors:
			b = b.OrderByRaw(dialect.Quote(described.Table+"."+column) + " desc nulls last")
		case dialect == db.Postgres && c.Nullable && !q.Cursors:
			b = b.OrderByRaw(dialect.Quote(described.Table+"."+column) + " asc nulls first")
		case q.Desc:
			b = b.OrderByDesc(column)
		default:
			b = b.OrderBy(column)
		}
	}

	return b
}

// Ordered streams the records, so that only their keys are held.
func (s source[T]) Ordered(ctx context.Context, q Query, limit int) ([]any, error) {
	b, _, err := s.exactly(ctx, q)
	if err != nil {
		return nil, err
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	var keys []any
	for record, err := range ordered(ctx, b, described, q).Limit(limit).Select(q.Key).Cursor[T](ctx) {
		if err != nil {
			return nil, err
		}
		keys = append(keys, reflect.ValueOf(&record).Elem().FieldByIndex(described.Key.Index).Interface())
	}

	return keys, nil
}
