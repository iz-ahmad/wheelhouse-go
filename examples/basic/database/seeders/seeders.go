// Package seeders fills the database with demo data.
package seeders

import (
	"context"
	"crypto/rand"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

var All = []laravel.Seeder{
	{Name: "users", Run: users},
}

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
