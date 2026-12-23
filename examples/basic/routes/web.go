// Package routes holds the application's routes.
package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

// Web registers the application's browser routes.
func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", func(*web.Request) *web.Response { return web.Text("The sample application.") })
	route.Get("/favicon.ico", func(*web.Request) *web.Response { return web.NoContent() })

	// Signs in without a password, for development and the browser tests. The
	// panel gets its own sign-in in a later milestone, which removes this.
	if cfg.App.Env == config.Local {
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
