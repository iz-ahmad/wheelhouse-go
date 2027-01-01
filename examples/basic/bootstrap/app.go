// Package bootstrap configures the application.
package bootstrap

import (
	"context"
	"os"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/database/migrations"
	"app/database/seeders"
	"app/models"
	"app/panel"
	"app/routes"
)

// Options is the application's configuration.
func Options() laravel.Options {
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Seeders:    seeders.All,
		Morphs:     []any{models.Product{}, models.Customer{}},
		Packages:   []laravel.Package{wheelhouse.New(configure)},
		Routes:     laravel.Routes{Web: routes.Web},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
		},
	}
}

func configure(cfg *wheelhouse.Config[models.User]) {
	// Lets the browser tests see a closed panel.
	if os.Getenv("BASIC_CLOSED") != "true" {
		cfg.CanAccess = staff
	}
	cfg.Grant = func(user *models.User) { user.Role = models.Admin }
	cfg.AllowAll = true
	// A list too long for one download is written by "go run . queue:work".
	cfg.Exports.Queue = true
	// Lets queued exports be tried with a handful of records.
	if direct, err := strconv.Atoi(os.Getenv("BASIC_EXPORT_DIRECT")); err == nil {
		cfg.Exports.Direct = direct
	}
	cfg.Resources = []resource.Resource{
		panel.Products{},
		resource.Of[models.Category](),
		panel.Customers{},
		panel.Suppliers{},
		panel.Tags{},
		panel.Users{},
		panel.Events{},
		panel.Notes{},
	}
}

func staff(_ context.Context, user *models.User) error {
	return auth.Allow(user.Staff())
}
