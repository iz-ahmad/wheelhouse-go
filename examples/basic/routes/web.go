// Package routes holds the application's routes.
package routes

import (
	"os"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", func(*web.Request) *web.Response { return web.Text("The sample application.") })
	route.Get("/favicon.ico", func(*web.Request) *web.Response { return web.NoContent() })

	// Passwordless sign-in for the browser tests, which sign in too often for
	// the panel's limits. Never turn it on where others can reach the server.
	if cfg.App.Env == config.Local && os.Getenv("BASIC_TEST_LOGIN") == "true" {
		route.Post("/dev/login/{email}", devLogin)
	}
}

func devLogin(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Where("email", "=", r.PathValue("email")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
