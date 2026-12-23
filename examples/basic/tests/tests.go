// Package tests starts the sample application for its feature tests.
package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// New starts the application with its seeded users on an in-memory database.
func New(t testing.TB, env map[string]string) *laraveltest.Client {
	t.Helper()

	values := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for name, value := range env {
		values[name] = value
	}
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(values), laraveltest.RefreshDatabase)
	client.Seed()

	return client
}
