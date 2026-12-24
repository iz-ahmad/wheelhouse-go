// Package testapp is the application that wheelhouse-go's tests run the panel
// in.
package testapp

import (
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func DatabaseURL() string {
	if url := os.Getenv("WHEELHOUSE_TEST_DATABASE_URL"); url != "" {
		return url
	}

	return "sqlite::memory:"
}

func Options(pkg laravel.Package) laravel.Options {
	options := laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Migrations: migrations(),
	}
	if pkg != nil {
		options.Packages = []laravel.Package{pkg}
	}

	return options
}

func New(t testing.TB, pkg laravel.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": DatabaseURL()}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, Options(pkg), with...)
}
