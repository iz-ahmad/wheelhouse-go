package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addIsAdminToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(t *schema.Blueprint) {
		t.Boolean("is_admin").Default(false)
	})
}
