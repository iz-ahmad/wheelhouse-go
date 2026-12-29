package records

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// IndexedColumns are the columns of each index of a table, in order. An index
// on an expression has none.
func IndexedColumns(ctx context.Context, table string) ([][]string, error) {
	indexes, err := schema.Indexes(ctx, table)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading the indexes of %s: %w", table, err)
	}
	out := make([][]string, len(indexes))
	for i, index := range indexes {
		out[i] = index.Columns
	}

	return out, nil
}

// MoreRows reports whether the table has more than n rows, reading no more. It
// tells a size, never a row, so no scope applies.
func MoreRows(ctx context.Context, table string, n int) (bool, error) {
	rows, err := db.Table(table).Limit(n + 1).Count(ctx)
	if err != nil {
		return false, fmt.Errorf("wheelhouse: counting %s: %w", table, err)
	}

	return rows > n, nil
}
