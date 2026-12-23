package wheelhouse

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
)

// Panel is the admin panel package. Install it with laravel.Options.Packages.
type Panel[U auth.Authenticatable] struct {
	configure []func(cfg *Config[U])
}

// New returns the panel for an application whose users are of type U. Each
// configure function changes the settings read from the environment.
func New[U auth.Authenticatable](configure ...func(cfg *Config[U])) *Panel[U] {
	return &Panel[U]{configure: configure}
}

// Register installs the panel in an application.
func (p *Panel[U]) Register(_ *laravel.Registrar) error {
	var cfg Config[U]
	for _, change := range p.configure {
		change(&cfg)
	}

	return nil
}
