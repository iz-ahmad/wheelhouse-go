package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createNotes(ctx context.Context) error {
	return schema.Create(ctx, "notes", func(t *schema.Blueprint) {
		t.ID()
		t.String("title")
		t.Morphs("subject")
		t.Timestamps()
	})
}
