package wheelhousetest_test

import (
	"context"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

func TestTheTrash(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return auth.Allow(true) }
		cfg.Resources = []resource.Resource{resource.Of[testapp.Note]()}
		cfg.AllowAll = true
	}))
	user := testapp.User{Name: "Admin", Email: "admin@example.com"}
	old, kept := testapp.Note{Title: "old"}, testapp.Note{Title: "kept"}
	for _, made := range []any{&user, &old, &kept} {
		var err error
		switch made := made.(type) {
		case *testapp.User:
			err = model.Create(client.Context(), made)
		case *testapp.Note:
			err = model.Create(client.Context(), made)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	notes := wheelhousetest.As(t, client, &user).Resource("notes")

	notes.Delete(old.ID).AssertNoContent()
	notes.AssertTrashed(old.ID).AssertDoesNotSee(old.ID)
	notes.Restore(old.ID).AssertNoContent()
	notes.AssertSees(old.ID)
	notes.Restore(old.ID).AssertNotFound()
	notes.ForceDelete(old.ID).AssertNotFound()
	notes.Delete(old.ID).AssertNoContent()
	notes.ForceDelete(old.ID).AssertNoContent()
	client.AssertDatabaseMissing("notes", map[string]any{"id": old.ID})

	a := app{client: client, admin: &user}
	for name, key := range map[string]any{"a live one": kept.ID, "a gone one": old.ID} {
		t.Run(name, func(t *testing.T) {
			fails(t, a, a.admin, func(p *wheelhousetest.Panel) { p.Resource("notes").AssertTrashed(key) }, "isn't in the trash")
		})
	}
}
