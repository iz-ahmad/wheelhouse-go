package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createStore(ctx context.Context) error {
	if err := schema.Create(ctx, "categories", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Unique()
		t.String("slug").Unique()
		t.Text("description").Nullable()
		t.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "products", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.Text("description").Nullable()
		t.ForeignID("category_id").Nullable().Index().Constrained()
		t.String("status").Nullable()
		t.BigInteger("price_amount").Nullable()
		t.String("price_currency").Nullable()
		t.Integer("stock").Nullable()
		t.Decimal("weight", 8, 3).Nullable()
		t.Timestamp("restocked_at").Nullable()
		t.Date("available_on").Nullable()
		t.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "customers", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("email").Unique()
		t.String("region").Index()
		t.Integer("orders").Default(0)
		t.Date("joined_on")
		t.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "suppliers", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("contact_email")
		t.String("country")
		t.Boolean("active").Default(true)
		t.Timestamps()
	})
}
