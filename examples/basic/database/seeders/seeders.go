// Package seeders fills the database with demo data.
package seeders

import (
	"context"
	"crypto/rand"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

// All is every seeder, run in order.
var All = []laravel.Seeder{
	{Name: "users", Run: users},
}

// users adds an administrator and a member. Their password is random and
// unused: development signs in through /dev/login.
func users(ctx context.Context) error {
	password, err := hash.Make(ctx, rand.Text())
	if err != nil {
		return err
	}

	_, err = db.Table("users").InsertOrIgnore(ctx,
		db.Values{"name": "Ada Admin", "email": "admin@example.com", "password": password, "is_admin": true},
		db.Values{"name": "Mel Member", "email": "member@example.com", "password": password, "is_admin": false},
	)

	return err
}
