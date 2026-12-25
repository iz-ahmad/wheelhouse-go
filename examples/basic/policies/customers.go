// Package policies says who may do what in the store.
package policies

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"app/models"
)

// ViewAnyCustomer lets the store's staff list customers.
func ViewAnyCustomer() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.Staff())
	}
}

// VisibleCustomers gives an admin every customer and everyone else those in
// the EU, which support looks after.
func VisibleCustomers(ctx context.Context, q *model.Builder[models.Customer]) *model.Builder[models.Customer] {
	if user := auth.User[models.User](ctx); user != nil && user.Role == models.Admin {
		return q
	}

	return q.WhereEq("region", "eu")
}
