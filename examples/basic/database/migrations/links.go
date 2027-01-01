package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createLinks(ctx context.Context) error {
	if err := schema.Create(ctx, "tags", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Unique()
		t.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "product_tag", func(t *schema.Blueprint) {
		t.ForeignID("product_id").Constrained().CascadeOnDelete()
		t.ForeignID("tag_id").Constrained().CascadeOnDelete()
		t.Unique("product_id", "tag_id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "product_supplier", func(t *schema.Blueprint) {
		t.ForeignID("supplier_id").Constrained().CascadeOnDelete()
		t.ForeignID("product_id").Constrained().CascadeOnDelete()
		t.Decimal("price", 10, 2).Nullable()
		t.String("note").Nullable()
		t.Timestamps()
		t.Unique("supplier_id", "product_id")
	})
}
