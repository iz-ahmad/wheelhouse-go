package wheelhouse

import (
	"io"

	"go.laravel.com/auth"
)

var LimitKey = limitKey

func SetInput[U auth.Authenticatable](p *Panel[U], r io.Reader) { p.input = r }
