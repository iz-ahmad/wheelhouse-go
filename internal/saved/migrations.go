package saved

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const (
	viewsTable       = "wheelhouse_views"
	preferencesTable = "wheelhouse_preferences"
	exportsTable     = "wheelhouse_exports"
	runsTable        = "wheelhouse_runs"
)

// Tables are the panel's own.
func Tables() []string { return []string{viewsTable, preferencesTable, exportsTable, runsTable} }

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
		{Name: "2026_12_29_000001_create_wheelhouse_exports_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, exportsTable, func(t *schema.Blueprint) {
				t.ID()
				t.String("panel").Length(64)
				exactly(ctx, t.String("user_id"))
				t.String("resource").Length(100)
				t.String("format").Length(8)
				t.String("name")
				t.String("path")
				t.String("locale").Length(32)
				t.Text("asked")
				t.String("state").Length(16)
				t.Integer("done")
				t.Integer("total")
				t.BigInteger("size")
				t.Text("problem")
				t.Timestamp("expires_at")
				t.Timestamps()
				t.Index("panel", "user_id", "id")
				t.Index("expires_at")
			})
		}},
		{Name: "2026_12_30_000001_create_wheelhouse_runs_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, runsTable, func(t *schema.Blueprint) {
				t.ID()
				t.String("panel").Length(64)
				exactly(ctx, t.String("user_id"))
				t.String("resource").Length(100)
				t.String("action").Length(64)
				t.String("locale").Length(32)
				t.Text("asked")
				t.Text("input")
				t.String("state").Length(16)
				t.Integer("total")
				t.Integer("handled")
				t.Integer("done")
				t.Integer("not_applicable")
				t.Integer("gone")
				t.Integer("refused")
				t.Integer("failed")
				exactly(ctx, t.String("last_key"))
				t.Text("refusals")
				t.Text("problem")
				t.Timestamp("expires_at")
				t.Timestamps()
				t.Index("panel", "user_id", "id")
				t.Index("expires_at")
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
