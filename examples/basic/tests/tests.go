// Package tests starts the sample application for its feature tests.
package tests

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/bootstrap"
	"app/models"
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

// As is the panel as a seeded user finds it.
func As(t testing.TB, client *laraveltest.Client, email string) *wheelhousetest.Panel {
	t.Helper()

	user, err := model.Query[models.User]().WhereEq("email", email).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return wheelhousetest.As(t, client, &user)
}

// SignIn starts the application and signs a seeded user in on the panel's page.
func SignIn(t testing.TB, email string) *laraveltest.Client {
	t.Helper()

	client := New(t, nil).WithHeader("Sec-Fetch-Site", "same-origin")
	client.Post("/admin/login", url.Values{"login": {email}, "password": {"password"}}).AssertAuthenticated()

	return client
}
