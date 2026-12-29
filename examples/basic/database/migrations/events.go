package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Events are paged in order of time, so the indexes end in it and in the key.
func createEvents(ctx context.Context) error {
	return schema.Create(ctx, "events", func(t *schema.Blueprint) {
		t.ID()
		t.String("kind")
		t.String("summary")
		t.Integer("duration_ms")
		t.Timestamps()
		t.Index("created_at", "id")
		t.Index("kind", "created_at", "id")
		t.Index("duration_ms", "id")
	})
}
