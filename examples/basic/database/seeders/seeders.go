// Package seeders fills the database with demo data.
package seeders

import (
	"context"
	"crypto/rand"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"

	"app/models"
)

var All = []laravel.Seeder{
	{Name: "users", Run: users},
	{Name: "categories", Run: categories},
	{Name: "products", Run: products},
	{Name: "tags", Run: tags},
	{Name: "customers", Run: customers},
	{Name: "notes", Run: notes},
	{Name: "events", Run: events},
}

// Rows carry their IDs, so seeding twice adds nothing.
func insert(ctx context.Context, table string, rows []db.Values) error {
	_, err := db.Table(table).InsertOrIgnore(ctx, rows...)

	return err
}

// stamp dates a row the given time before now.
func stamp(ctx context.Context, row db.Values, ago time.Duration) db.Values {
	at := date.Now(ctx).Add(-ago).UTC().Truncate(time.Second)
	row["created_at"], row["updated_at"] = at, at

	return row
}

func users(ctx context.Context) error {
	// Known only in development, so that a deployed copy of the sample has no
	// password anyone can guess.
	secret := rand.Text()
	if env := config.From(ctx).App.Env; env == config.Local || env == config.Testing {
		secret = "password"
	}
	password, err := hash.Make(ctx, secret)
	if err != nil {
		return err
	}

	var rows []db.Values
	for i, user := range []struct{ name, email, role string }{
		{"Ada Admin", "admin@example.com", models.Admin},
		{"Sam Support", "support@example.com", models.Support},
		{"Mel Member", "member@example.com", models.Member},
	} {
		rows = append(rows, stamp(ctx, db.Values{
			"id": i + 1, "name": user.name, "email": user.email, "password": password, "role": user.role,
		}, time.Duration(400-i)*24*time.Hour))
	}

	return insert(ctx, "users", rows)
}
