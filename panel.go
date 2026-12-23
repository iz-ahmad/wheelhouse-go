package wheelhouse

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
)

// Panel is the admin panel package. Install it with laravel.Options.Packages.
type Panel[U auth.Authenticatable] struct {
	configure []func(cfg *Config[U])
	cfg       Config[U]
}

// New returns the panel for an application whose users are of type U. Each
// configure function changes the settings read from the environment.
func New[U auth.Authenticatable](configure ...func(cfg *Config[U])) *Panel[U] {
	return &Panel[U]{configure: configure}
}

// Register installs the panel in an application. It returns one error naming
// every bad setting.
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

	return found.Err()
}

// Path is where the panel is served. It is set once the application has
// started.
func (p *Panel[U]) Path() string {
	return p.cfg.Path
}
