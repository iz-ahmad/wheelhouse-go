package records

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/pagination"
)

const (
	longestCursor = 2000
	// The framework checks a cursor's columns but not which way they ran, so
	// ours says.
	orderMark = "_order"
)

func orderOf(q Query) string {
	if q.Desc {
		return "-" + q.Sort
	}

	return q.Sort
}

// readCursor is the zero cursor, the first page, for anything that isn't a
// cursor of this order.
func readCursor(q Query) pagination.Cursor {
	if q.Cursor == "" || len(q.Cursor) > longestCursor {
		return pagination.Cursor{}
	}
	cursor, err := pagination.ParseCursor(q.Cursor)
	if err != nil || cursor.Values[orderMark] != orderOf(q) {
		return pagination.Cursor{}
	}
	for _, value := range cursor.Values {
		// PostgreSQL holds no zero byte in text, and fails on one.
		if text, ok := value.(string); ok && strings.ContainsRune(text, 0) {
			return pagination.Cursor{}
		}
	}

	return cursor
}

func writeCursor(cursor pagination.Cursor, q Query) string {
	if cursor.IsZero() {
		return ""
	}
	cursor.Values[orderMark] = orderOf(q)

	return cursor.String()
}

// after is the page of b, already in order, past or before q's cursor.
func after[T any](ctx context.Context, b *db.Query, q Query) (Page, error) {
	at := q.Page
	at.Number, at.Cursor = 1, readCursor(q)
	page, err := b.CursorPaginate[T](ctx, at)
	if err != nil {
		return Page{}, err
	}

	return Page{
		Records: pointers(page.Items()), More: page.HasMorePages(),
		Previous: writeCursor(page.PreviousCursor(), q), Next: writeCursor(page.NextCursor(), q),
	}, nil
}
