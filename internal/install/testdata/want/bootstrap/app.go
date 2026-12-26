package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"

	"app/database/migrations"
	"app/models"
	"app/panel"
	"app/routes"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{wheelhouse.New(panel.Configure)},
		Routes: laravel.Routes{
			Web: routes.Web,
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
		},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
	}
}
