package testapp

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func migrations() []db.Migration {
	return []db.Migration{{
		Name: "2026_12_23_000000_create_test_tables",
		Run: func(ctx context.Context) error {
			return errors.Join(
				schema.Create(ctx, "users", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.String("email")
					t.String("password")
					t.String("remember_token").Nullable()
					t.Boolean("is_admin").Default(false)
					t.Timestamp("suspended_at").Nullable()
					t.Timestamp("deleted_at").Nullable()
					t.Text("two_factor").Nullable()
				}),
				schema.Create(ctx, "posts", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("team_id")
					t.BigInteger("author_id")
					t.String("title")
					t.Text("body").Nullable()
					t.BigInteger("price_amount")
					t.String("price_currency")
				}),
				schema.Create(ctx, "tags", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					// For search, where the database has such an index. A sort can't use it.
					if d := db.From(ctx).Dialect(); d == db.MySQL || d == db.MariaDB {
						t.FullText("name")
					}
				}),
				schema.Create(ctx, "profiles", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("user_id")
					t.String("bio")
				}),
				schema.Create(ctx, "comments", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("post_id")
					t.String("body")
				}),
				schema.Create(ctx, "post_tag", func(t *schema.Blueprint) {
					t.BigInteger("post_id")
					t.BigInteger("tag_id")
				}),
			)
		},
	}, {
		Name: "2026_12_27_000000_create_key_tables",
		Run: func(ctx context.Context) error {
			return errors.Join(
				schema.Create(ctx, "handles", func(t *schema.Blueprint) {
					id := t.String("id").Primary()
					// MySQL and MariaDB compare keys without case by default.
					if dialect := db.From(ctx).Dialect(); dialect == db.MySQL || dialect == db.MariaDB {
						id.Collation("utf8mb4_bin")
					}
					t.String("name")
				}),
				schema.Create(ctx, "devices", func(t *schema.Blueprint) {
					t.UUID("id").Primary()
					t.String("name")
				}),
			)
		},
	}, {
		Name: "2026_12_24_000000_create_store_tables",
		Run: func(ctx context.Context) error {
			return errors.Join(
				schema.Create(ctx, "categories", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("team_id")
					t.String("name")
				}),
				schema.Create(ctx, "products", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.Text("description").Nullable()
					t.String("status")
					t.BigInteger("price_amount")
					t.String("price_currency")
					t.BigInteger("category_id").Nullable()
					t.Decimal("weight", 10, 3).Nullable()
					t.BigInteger("stock")
					t.Boolean("active")
					t.String("api_token").Nullable()
					t.String("cost_note")
					t.Date("released_on").Nullable()
					t.Timestamps()
				}),
			)
		},
	}, {
		Name: "2026_12_25_000000_create_write_tables",
		Run: func(ctx context.Context) error {
			return errors.Join(
				schema.Create(ctx, "offers", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.BigInteger("price_amount").Nullable()
					t.String("price_currency")
				}),
				schema.Create(ctx, "orders", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("total")
				}),
				schema.Create(ctx, "shipments", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("order_id")
				}),
				schema.Create(ctx, "codes", func(t *schema.Blueprint) {
					t.String("id").Primary()
					t.String("name")
				}),
				schema.Create(ctx, "tickets", func(t *schema.Blueprint) {
					t.String("id").Primary()
					t.Timestamps()
				}),
				schema.Create(ctx, "parts", func(t *schema.Blueprint) {
					t.ID()
					t.ForeignID("category_id").Constrained()
					t.String("name")
					t.BigInteger("qty")
					t.Check("parts_qty_check", "qty >= 0")
				}),
				schema.Create(ctx, "widgets", func(t *schema.Blueprint) {
					t.ID()
					t.String("name").Unique()
					t.Boolean("active").Default(true)
					t.Integer("rank").Default(7)
				}),
				schema.Create(ctx, "meetings", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.Text("note").Nullable()
					t.Timestamp("starts_at").Nullable()
					t.Double("ratio").Nullable()
					t.Integer("seats")
					t.Integer("fee_amount")
					t.String("fee_currency")
					t.Boolean("online").Nullable()
					t.BigInteger("deposit").Nullable()
					t.String("alias").Nullable()
				}),
				schema.Create(ctx, "gauges", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.Double("reading")
				}),
				schema.Create(ctx, "gadgets", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.String("trail")
				}),
			)
		},
	}, {
		Name: "2026_12_29_000000_create_trash_tables",
		Run: func(ctx context.Context) error {
			return errors.Join(
				schema.Create(ctx, "folders", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
					t.Timestamps()
					t.Timestamp("deleted_at").Nullable()
				}),
				schema.Create(ctx, "notes", func(t *schema.Blueprint) {
					t.ID()
					t.String("title")
					t.BigInteger("folder_id").Nullable()
					t.Text("body").Nullable()
					t.BigInteger("rank")
					t.Timestamps()
					t.Timestamp("deleted_at").Nullable()
				}),
				schema.Create(ctx, "pins", func(t *schema.Blueprint) {
					t.ID()
					t.ForeignID("note_id").Constrained()
				}),
			)
		},
	}, {
		Name: "2026_12_29_100000_create_samples_table",
		Run: func(ctx context.Context) error {
			return schema.Create(ctx, "samples", func(t *schema.Blueprint) {
				t.ID()
				t.Date("day")
				t.Decimal("amount", 12, 2)
				t.Timestamp("taken_at")
				t.Text("memo")
				t.Integer("level")
				// The large list measured in internal/records is ordered by it.
				t.Index("taken_at", "id")
			})
		},
	}, {
		Name: "2027_01_01_000000_create_relation_tables",
		Run: func(ctx context.Context) error {
			return errors.Join(
				schema.Create(ctx, "projects", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("team_id")
					t.String("name")
				}),
				schema.Create(ctx, "environments", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("project_id")
					t.String("name")
					t.Timestamp("deleted_at").Nullable()
				}),
				schema.Create(ctx, "deployments", func(t *schema.Blueprint) {
					t.ID()
					t.BigInteger("environment_id")
					t.String("name")
					t.Timestamp("deleted_at").Nullable()
				}),
				schema.Create(ctx, "attachments", func(t *schema.Blueprint) {
					t.ID()
					t.String("attachable_type")
					t.BigInteger("attachable_id")
					t.String("name")
				}),
				schema.Create(ctx, "reminders", func(t *schema.Blueprint) {
					t.ID()
					t.String("body")
					t.String("subject_type").Nullable()
					t.BigInteger("subject_id").Nullable()
				}),
				schema.Create(ctx, "memos", func(t *schema.Blueprint) {
					t.ID()
					t.String("owner_type")
					t.String("owner_id")
					t.String("name")
				}),
				schema.Create(ctx, "videos", func(t *schema.Blueprint) {
					t.ID()
					t.String("title")
				}),
				schema.Create(ctx, "labels", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
				}),
				schema.Create(ctx, "labelables", func(t *schema.Blueprint) {
					t.BigInteger("label_id")
					t.BigInteger("labelable_id")
					t.String("labelable_type")
					t.Unique("label_id", "labelable_id", "labelable_type")
				}),
				schema.Create(ctx, "roles", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
				}),
				schema.Create(ctx, "members", func(t *schema.Blueprint) {
					t.ID()
					t.String("name")
				}),
				schema.Create(ctx, "member_role", func(t *schema.Blueprint) {
					t.BigInteger("member_id")
					t.BigInteger("role_id")
					t.String("level").Default("member")
					t.Timestamp("created_at").Nullable()
					t.Timestamp("updated_at").Nullable()
					t.Unique("member_id", "role_id")
				}),
			)
		},
	}, {
		Name: "2027_01_01_000000_create_member_grants_table",
		Run: func(ctx context.Context) error {
			return errors.Join(
				// No unique index, so a role can be granted twice.
				schema.Create(ctx, "member_grants", func(t *schema.Blueprint) {
					t.BigInteger("member_id")
					t.BigInteger("role_id")
					t.String("level").Default("member")
					t.Timestamp("created_at").Nullable()
					t.Timestamp("updated_at").Nullable()
				}),
				// A role seats one member.
				schema.Create(ctx, "seats", func(t *schema.Blueprint) {
					t.BigInteger("member_id")
					t.BigInteger("role_id")
					t.Unique("role_id")
				}),
			)
		},
	}}
}
