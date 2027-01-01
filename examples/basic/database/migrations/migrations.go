// Package migrations holds the application's database migrations.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
)

var All = []db.Migration{
	{Name: "2026_12_23_000000_create_users_table", Run: createUsers},
	{Name: "2026_12_24_000000_create_store_tables", Run: createStore},
	{Name: "2026_12_29_000000_add_trash_to_products", Run: addTrash},
	{Name: "2026_12_29_100000_create_events_table", Run: createEvents},
	{Name: "2026_12_29_200000_create_jobs_table", Run: queue.CreateTables},
	{Name: "2027_01_01_000000_create_link_tables", Run: createLinks},
	{Name: "2027_01_01_100000_create_notes_table", Run: createNotes},
}

func createUsers(ctx context.Context) error {
	return schema.Create(ctx, "users", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("email").Unique()
		t.String("password")
		t.String("remember_token").Nullable()
		t.String("role")
		t.Timestamps()
	})
}
