// Package bootstrap configures the application.
package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"

	"app/database/migrations"
)

// Options is the application's configuration.
func Options() laravel.Options {
	return laravel.Options{
		Packages:   []laravel.Package{wheelhouse.New(panel.Configure)},
		Migrations: migrations.All, // the schema
		Drivers:    []db.Driver{},
	}
}
