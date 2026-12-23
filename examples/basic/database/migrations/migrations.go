// Package migrations holds the application's database migrations.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All is every migration, run in name order.
var All = []db.Migration{
	{Name: "2026_12_23_000000_create_users_table", Run: createUsers},
}

func createUsers(ctx context.Context) error {
	return schema.Create(ctx, "users", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("email").Unique()
		t.String("password")
		t.String("remember_token").Nullable()
		t.Boolean("is_admin").Default(false)
		t.Timestamps()
	})
}
