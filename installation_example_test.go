package wheelhouse_test

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/schema"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	models "github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// The code of docs/installation.md, so that it compiles.

// Configure says who may use the panel and what it shows.
func Configure(cfg *wheelhouse.Config[models.User]) {
	cfg.CanAccess = func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsAdmin)
	}
	cfg.Grant = func(user *models.User) { user.IsAdmin = true }

	// Whoever may open the panel may do everything with a resource that has no
	// policy.
	cfg.AllowAll = true
	cfg.Resources = []resource.Resource{
		resource.Of[models.User](),
	}
}

func Example_installation() {
	panel := struct {
		Configure func(*wheelhouse.Config[models.User])
	}{Configure}
	_ = laravel.Options{
		Packages: []laravel.Package{wheelhouse.New(panel.Configure)},
	}
}

type flagged struct {
	IsAdmin bool `json:"-" db:",default"`
}

var _ = flagged{}

func addIsAdminToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(t *schema.Blueprint) {
		t.Boolean("is_admin").Default(false)
	})
}

var _ = addIsAdminToUsersTable
