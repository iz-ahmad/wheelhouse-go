package wheelhouse

import (
	"slices"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
)

// The reader's choices are kept in a cookie, so that the server knows the
// theme before the first paint.
const preferencesCookie = "wheelhouse_preferences"

func themes() []string   { return []string{"system", "light", "dark"} }
func sidebars() []string { return []string{"open", "collapsed"} }

// Whether a single key runs a shortcut.
func shortcuts() []string { return []string{"on", "off"} }

type preferencesForm struct {
	Theme     string `json:"theme"`
	Sidebar   string `json:"sidebar"`
	Shortcuts string `json:"shortcuts"`
}

func (f *preferencesForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Theme, rule.Required, rule.In(themes()...)),
		rule.Field(&f.Sidebar, rule.Required, rule.In(sidebars()...)),
		rule.Field(&f.Shortcuts, rule.Required, rule.In(shortcuts()...)),
	)
}

func (p *Panel[U]) savePreferences(r *web.Request) *web.Response {
	form, err := r.Validate[preferencesForm]()
	if err != nil {
		return web.Fail(err)
	}

	// The response takes Secure and SameSite from the session's settings.
	value := form.Theme + "." + form.Sidebar + "." + form.Shortcuts
	keep := cookie.New(preferencesCookie, value, 365*24*time.Hour) //nolint:gosec
	keep.Path = p.cfg.Path

	return web.NoContent().WithCookie(keep)
}

// readPreferences answers the defaults for anything it didn't write.
func readPreferences(r *web.Request) api.Preferences {
	theme, rest, _ := strings.Cut(r.CookieValue(preferencesCookie), ".")
	sidebar, keys, _ := strings.Cut(rest, ".")
	if !slices.Contains(themes(), theme) {
		theme = themes()[0]
	}
	if !slices.Contains(sidebars(), sidebar) {
		sidebar = sidebars()[0]
	}
	if !slices.Contains(shortcuts(), keys) {
		keys = shortcuts()[0]
	}

	return api.Preferences{Theme: theme, Sidebar: sidebar, Shortcuts: keys}
}
