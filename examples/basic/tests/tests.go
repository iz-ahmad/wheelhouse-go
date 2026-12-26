// Package tests starts the sample application for its feature tests.
package tests

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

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

// SignIn starts the application and signs a seeded user in on the panel's page.
func SignIn(t testing.TB, email string) *laraveltest.Client {
	t.Helper()

	client := New(t, nil).WithHeader("Sec-Fetch-Site", "same-origin")
	client.Post("/admin/login", url.Values{"login": {email}, "password": {"password"}}).AssertAuthenticated()

	return client
}
