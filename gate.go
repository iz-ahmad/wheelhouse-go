package wheelhouse

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/security"
)

// gate decides who reaches the panel's routes.
type gate[U auth.Authenticatable] struct {
	canAccess auth.Ability[U]
	// debug allows the notice page to say how to open a closed panel.
	debug bool
	// broken is why the panel can't be served at all, or nil.
	broken error
	// except are the path patterns the application left out of CSRF checks.
	except []string
	// styles are the stylesheets of the notice page.
	styles []string
}

// newGate checks the web middleware group. It runs while routes are built,
// which can't fail startup, so what it finds closes every panel route.
func newGate[U auth.Authenticatable](cfg Config[U], debug bool, stack web.Stack, styles []string) gate[U] {
	var found problems.List
	security.CheckStack(stack, &found)
	security.CheckSessions[U](stack, &found)
	csrf, _ := security.Find[middleware.ValidateCSRFToken](stack)

	return gate[U]{canAccess: cfg.CanAccess, debug: debug, broken: found.Err(), except: csrf.Except, styles: styles}
}

// Handle calls next only for a user who may open the panel.
func (g gate[U]) Handle(r *web.Request, next web.Next) *web.Response {
	switch {
	case g.broken != nil:
		return web.Fail(g.broken)
	case writes(r.Method) && r.Is(g.except...):
		return web.Fail(fmt.Errorf("wheelhouse: bootstrap/app.go: middleware.ValidateCSRFToken's Except (%q) leaves this panel request unchecked. Remove the pattern: the panel's writes need the CSRF check",
			strings.Join(g.except, ", ")))
	case g.canAccess == nil:
		hint := ""
		if g.debug {
			hint = "Set Config.CanAccess to say who may open it."
		}

		return g.refuse(r, auth.Deny(closed), http.StatusForbidden, closed, hint)
	case !auth.Check(r):
		return g.refuse(r, auth.ErrUnauthenticated, http.StatusUnauthorized, "Sign in to the application to open this panel.", "")
	}

	err := auth.Authorize(r, g.canAccess)
	var denial *auth.Denial
	switch {
	case err == nil:
		return next(r)
	// A panel hidden with auth.DenyAsNotFound must not say it is there.
	case errors.As(err, &denial) && denial.Status != http.StatusNotFound:
		return g.refuse(r, denial, denial.Status, closed, "")
	default:
		return web.Fail(err)
	}
}

const closed = "You don't have access to this panel."

func writes(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// refuse answers an API request with err as JSON, and a browser with the
// notice page.
func (g gate[U]) refuse(r *web.Request, err error, status int, message, hint string) *web.Response {
	if r.ExpectsJSON() {
		return web.Fail(err)
	}

	return web.View("wheelhouse::notice", page{Title: message, Hint: hint, Styles: g.styles}).WithStatus(status)
}

// web registers the panel's pages and API in the web middleware group.
// stacks are the application's, after all its changes to them.
func (p *Panel[U]) web(route *routing.Router, app *config.Config, stacks *laravel.Middleware) {
	var stack web.Stack
	if stacks != nil {
		stack = stacks.Web
	}

	guard := newGate(p.cfg, app.App.Debug, stack, p.links.styles)
	panel := route.Middleware(security.Headers{})
	// A closed panel must not sign anyone in, or out.
	if guard.broken == nil && !signsIn[U](stack) {
		panel = panel.Middleware(auth.Session[U]{})
	}
	panel = panel.Middleware(guard)

	path := p.cfg.Path
	endpoints := panel.Prefix(path + "/api/v1").JSON()
	handlers := map[string]web.Handler{"meta": p.meta}
	for _, op := range api.Operations() {
		endpoints.Match([]string{op.Method}, op.Path, handlers[op.ID]).Name("wheelhouse.api." + op.ID)
	}
	other := panel.Prefix(path + "/api").JSON()
	unknown := func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) }
	// Not Any: a route for every method would conflict with the pages.
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	other.Match(methods, "", unknown)
	other.Match(methods, "/{rest...}", unknown)

	panel.Get(path, p.shell).Name("wheelhouse.home")
	panel.Get(path+"/{rest...}", p.shell)
}

// signsIn reports whether the web group already authenticates users of type U.
func signsIn[U auth.Authenticatable](stack web.Stack) bool {
	_, session := security.Find[auth.Session[U]](stack)
	_, guard := security.Find[auth.RequestGuard[U]](stack)

	return session || guard
}
