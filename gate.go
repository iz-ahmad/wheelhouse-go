package wheelhouse

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/lang"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/security"
)

type gate[U auth.Authenticatable] struct {
	canAccess auth.Ability[U]
	debug     bool
	broken    error
	except    []string
	path      string
	frame     frame
	door      door
	own       bool
	// warn logs what is wrong with the resources, the first time it is called.
	warn func()
}

// way is where a guest signs in.
type way int

const (
	ownPage way = iota
	applicationsPage
	nowhere
)

// A request guard signs nobody in through the panel.
func (g gate[U]) signInWith(r *web.Request) way {
	theirs := urls.Has(r, "login")
	switch {
	case theirs && (g.door.Guarded || !g.own):
		return applicationsPage
	case g.door.Guarded:
		return nowhere
	default:
		return ownPage
	}
}

// Route building can't fail startup, so problems found here close the panel.
func newGate[U auth.Authenticatable](cfg Config[U], debug bool, stack web.Stack, look frame) gate[U] {
	var found problems.List
	security.CheckStack(stack, &found)
	security.CheckSessions[U](stack, &found)
	csrf, _ := security.Find[middleware.ValidateCSRFToken](stack)

	return gate[U]{
		canAccess: cfg.CanAccess, debug: debug, broken: found.Err(), except: csrf.Except,
		path: cfg.Path, frame: look, door: newDoor[U](stack), own: cfg.OwnSignIn,
	}
}

func (g gate[U]) Handle(r *web.Request, next web.Next) *web.Response {
	if res := g.shut(r); res != nil {
		return res
	}
	if !auth.Check(r) {
		return g.askToSignIn(r)
	}

	err := auth.Authorize(r, g.canAccess)
	var denial *auth.Denial
	switch {
	case err == nil:
		return next(r)
	// auth.DenyAsNotFound must not reveal the panel.
	case errors.As(err, &denial) && denial.Status != http.StatusNotFound:
		return g.refuse(r, denial, denial.Status, closed, "", g.offerSignOut(r))
	default:
		return web.Fail(err)
	}
}

// doorway is the part of the gate that signing in and out pass: a panel that is
// closed to everyone has no way in.
type doorway[U auth.Authenticatable] struct{ gate gate[U] }

func (d doorway[U]) Handle(r *web.Request, next web.Next) *web.Response {
	if res := d.gate.shut(r); res != nil {
		return res
	}

	return next(r)
}

// shut is the answer of a panel that nobody gets through, or nil.
func (g gate[U]) shut(r *web.Request) *web.Response {
	g.warn()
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
	}

	return nil
}

func (g gate[U]) askToSignIn(r *web.Request) *web.Response {
	way := g.signInWith(r)
	if way == nowhere {
		return g.refuse(r, auth.ErrUnauthenticated, http.StatusUnauthorized, "Sign in to the application to open this panel.", "")
	}
	// The framework remembers the page and goes to the application's login.
	if way == applicationsPage || r.ExpectsJSON() {
		return web.Fail(auth.ErrUnauthenticated)
	}
	remember(r)

	return web.Redirect(g.path + "/login")
}

const closed = "You don't have access to this panel."

func writes(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// The paths are "" where the panel offers no such thing.
func (g gate[U]) signInPath(r *web.Request) string {
	if g.signInWith(r) == nowhere {
		return ""
	}

	return g.path + "/login"
}

func (g gate[U]) signOutPath() string {
	if g.door.Guarded {
		return ""
	}

	return g.path + "/logout"
}

// A refused user can sign out, and then sign in as someone else.
func (g gate[U]) offerSignOut(r *web.Request) func(*page) {
	return func(view *page) {
		if view.SignOut = g.signOutPath(); view.SignOut == "" {
			return
		}
		user := signedIn(auth.User[U](r))
		who := user.Name
		if user.Email != "" {
			who += " (" + user.Email + ")"
		}
		view.SignedInAs = lang.Get(r, "Signed in as :who.", "who", who)
	}
}

func (g gate[U]) refuse(r *web.Request, err error, status int, message, hint string, with ...func(*page)) *web.Response {
	if r.ExpectsJSON() {
		return web.Fail(err)
	}

	view := g.frame.page(r)
	view.Title = lang.Get(r, message)
	if hint != "" {
		view.Hint = lang.Get(r, hint)
	}
	for _, add := range with {
		add(&view)
	}

	return web.View("wheelhouse::notice", view).WithStatus(status)
}

func (p *Panel[U]) web(route *routing.Router, app *config.Config, stacks *laravel.Middleware) {
	var stack web.Stack
	if stacks != nil {
		stack = stacks.Web
	}

	guard := newGate(p.cfg, app.App.Debug, stack, p.frame())
	open := route.Middleware(security.Headers{})
	// A closed panel must not sign anyone in, or out.
	if guard.broken == nil && !signsIn[U](stack) {
		open = open.Middleware(auth.Session[U]{})
	}
	// Not at startup, which every command of the application goes through.
	guard.warn = sync.OnceFunc(p.warn)
	p.gate = guard
	entry := open.Middleware(doorway[U]{guard})
	entry.Get(p.cfg.Path+"/login", p.signInPage).Name("wheelhouse.login")
	entry.Post(p.cfg.Path+"/login", p.signIn)
	entry.Post(p.cfg.Path+"/logout", p.signOut).Name("wheelhouse.logout")
	panel := open.Middleware(guard)

	path := p.cfg.Path
	endpoints := panel.Prefix(path + "/api/v1").JSON()
	handlers := map[string]web.Handler{
		"meta":         p.meta,
		"search":       p.search,
		"counts":       p.counts,
		"resource":     p.resource,
		"records":      p.searching(p.records),
		"matching":     p.searching(p.matching),
		"totals":       p.searching(p.totals),
		"export":       p.limited("export", p.export, rate.PerMinute(exportsPerMinute), rate.PerDay(exportsPerDay)),
		"exports":      p.exports,
		"removeExport": p.removeExport,
		"exportFile":   p.exportFile,
		"preferences":  p.savePreferences,
		"detail":       p.detailPage,
		"form":         p.form,
		"create":       p.change(p.create),
		"record":       p.record,
		"update":       p.change(p.update),
		"editField":    p.change(p.editField),
		"delete":       p.change(p.remove),
		"trashed":      p.trashed,
		"restore":      p.change(p.restore),
		"forceDelete":  p.change(p.forceDelete),
		"options":      p.find(p.options),

		"attach":      p.change(p.attach),
		"detach":      p.change(p.detach),
		"linkValues":  p.linkValues,
		"editLink":    p.change(p.editLink),
		"linkOptions": p.find(p.linkOptions),

		"actionForm":    p.actionForm,
		"actionOptions": p.find(p.actionOptions),
		"runAction":     p.change(p.runAction),
		"startAction":   p.change(p.startAction),
		"runSelection":  p.change(p.runSelection),

		"queueSelection": p.change(p.queueSelection),
		"runs":           p.listRuns,
		"stopRun":        p.stopRun,
		"removeRun":      p.removeRun,

		"tabCounts":     p.tabCounts,
		"filterOptions": p.find(p.filterOptions),

		"views":      p.views,
		"addView":    p.addView,
		"changeView": p.changeView,
		"removeView": p.removeView,
		"columns":    p.columns,
	}
	for _, op := range api.Operations() {
		route := endpoints.Match([]string{op.Method}, op.Path, handlers[op.ID]).Name("wheelhouse.api." + op.ID)
		if op.Live {
			route.Precognitive()
		}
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

func (p *Panel[U]) warn() {
	for _, s := range p.screens {
		if why := s.CreateWarning(); why != "" {
			slog.Warn("wheelhouse: records can't be created.", "resource", s.Slug, "reason", why)
		}
	}
}

func signsIn[U auth.Authenticatable](stack web.Stack) bool {
	_, session := security.Find[auth.Session[U]](stack)
	_, guard := security.Find[auth.RequestGuard[U]](stack)

	return session || guard
}
