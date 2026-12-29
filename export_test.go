package wheelhouse

import (
	"io"
	"slices"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

var LimitKey = limitKey

func SetInput[U auth.Authenticatable](p *Panel[U], r io.Reader) { p.input = r }

// ScreenOf is a resource's screen, to hand to a job as a request would.
func ScreenOf[U auth.Authenticatable](p *Panel[U], slug string) *screens.Screen {
	return p.screens[slices.IndexFunc(p.screens, func(s *screens.Screen) bool { return s.Slug == slug })]
}
