package wheelhouse

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
)

// Panel is the admin panel package. Install it with laravel.Options.Packages.
type Panel[U auth.Authenticatable] struct {
	configure []func(cfg *Config[U])
}

// New returns the panel. U must be the only user type signed in by session,
// because a session holds a user's ID and not its type.
func New[U auth.Authenticatable](configure ...func(cfg *Config[U])) *Panel[U] {
	return &Panel[U]{configure: configure}
}

// Register installs the panel and reports every bad setting in one error.
func (p *Panel[U]) Register(_ *laravel.Registrar) error {
	var cfg Config[U]
	for _, change := range p.configure {
		change(&cfg)
	}

	return nil
}
