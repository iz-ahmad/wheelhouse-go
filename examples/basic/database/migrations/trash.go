package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A deleted product waits in the panel's trash.
func addTrash(ctx context.Context) error {
	return schema.Alter(ctx, "products", func(t *schema.Blueprint) {
		t.Timestamp("deleted_at").Nullable()
	})
}
