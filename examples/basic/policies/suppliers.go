package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

// ViewAnySupplier keeps suppliers to admins.
func ViewAnySupplier() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.Role == models.Admin)
	}
}
