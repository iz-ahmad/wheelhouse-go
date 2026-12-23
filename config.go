package wheelhouse

import "go.laravel.com/auth"

// Config is the panel's settings. The panel reads them from the environment
// when the application starts, then calls the functions given to [New].
type Config[U auth.Authenticatable] struct{}
