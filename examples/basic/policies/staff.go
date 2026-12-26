package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

// Staff lets whoever works for the store.
func Staff() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.Staff())
	}
}

// Admins lets the store's admins only.
func Admins() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.Role == models.Admin)
	}
}

// Any asks the ability about every record alike.
func Any[T any](ability func() auth.Ability[models.User]) func(*T) auth.Ability[models.User] {
	return func(*T) auth.Ability[models.User] { return ability() }
}
