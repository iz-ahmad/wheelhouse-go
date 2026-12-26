package saved

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const (
	viewsTable       = "wheelhouse_views"
	preferencesTable = "wheelhouse_preferences"
)

// Tables are the panel's own.
func Tables() []string { return []string{viewsTable, preferencesTable} }

// Migrations creates them.
func Migrations() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_27_000001_create_wheelhouse_views_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, viewsTable, func(t *schema.Blueprint) {
				t.ID()
				t.String("panel").Length(64)
				exactly(ctx, t.String("user_id"))
				t.String("resource").Length(100)
				exactly(ctx, t.String("name").Length(100))
				t.Text("query")
				t.Timestamps()
				t.Unique("panel", "user_id", "resource", "name")
			})
		}},
		{Name: "2026_12_27_000002_create_wheelhouse_preferences_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, preferencesTable, func(t *schema.Blueprint) {
				t.ID()
				t.String("panel").Length(64)
				exactly(ctx, t.String("user_id"))
				t.String("name").Length(191)
				t.Text("value")
				t.Timestamps()
				t.Unique("panel", "user_id", "name")
			})
		}},
	}
}

// exactly keeps MySQL and MariaDB from taking "abc" for "ABC", as their default
// collations do.
func exactly(ctx context.Context, column *db.Column) {
	if dialect := db.From(ctx).Dialect(); dialect == db.MySQL || dialect == db.MariaDB {
		column.Collation("utf8mb4_bin")
	}
}
