// Package panel sets up the admin panel.
package panel

import (
	"context"

	"go.laravel.com/auth"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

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
		resource.Of[models.Post](),
		resource.Of[models.User](),
	}
}
