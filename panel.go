package wheelhouse

import (
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
)

// Panel is the admin panel package. Install it with laravel.Options.Packages.
type Panel[U auth.Authenticatable] struct {
	configure []func(cfg *Config[U])
	cfg       Config[U]
	links     links
}

// New returns the panel for an application whose users are of type U. Each
// configure function changes the settings read from the environment.
//
// U must be the only user type the application signs in by session: a session
// holds a user's ID and not its type.
func New[U auth.Authenticatable](configure ...func(cfg *Config[U])) *Panel[U] {
	return &Panel[U]{configure: configure}
}

// Register installs the panel in an application: its views, its asset route
// and, in the web middleware group, its pages and API. It returns one error
// naming every bad setting.
func (p *Panel[U]) Register(app *laravel.Registrar) error {
	env, appName := app.Env(), app.Config().App.Name

	cfg := Config[U]{
		Path:  env.String("WHEELHOUSE_PATH", defaultPath),
		Brand: Brand{Name: env.String("WHEELHOUSE_BRAND", appName)},
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	var found problems.List
	cfg.check(appName, &found)
	p.cfg = cfg
	if err := found.Err(); err != nil {
		return err
	}

	files, pages, err := embedded()
	if err != nil {
		return fmt.Errorf("wheelhouse: the panel's interface can't be loaded: %w", err)
	}
	p.links = linksTo(cfg.Path, files.Entry())

	app.Views("wheelhouse", pages)
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Get(cfg.Path+"/assets/{file...}", files.Serve).Name("wheelhouse.assets")
	})

	// The stacks are read while routes are built, after the application has
	// changed them.
	var stacks *laravel.Middleware
	app.Middleware(func(m *laravel.Middleware) { stacks = m })
	app.Web(func(route *routing.Router, settings *config.Config) { p.web(route, settings, stacks) })

	return nil
}

// Path is where the panel is served. It is set once the application has
// started.
func (p *Panel[U]) Path() string {
	return p.cfg.Path
}
