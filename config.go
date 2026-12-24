package wheelhouse

import "go.laravel.com/auth"

// Config is read from the environment at startup, then changed by the functions
// given to [New].
type Config[U auth.Authenticatable] struct{}
