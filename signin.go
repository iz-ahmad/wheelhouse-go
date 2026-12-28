package wheelhouse

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/event"
	"go.laravel.com/lang"
	"go.laravel.com/rate"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/security"
)

const (
	// The framework's own words, so the application's translations apply.
	mismatch = "These credentials do not match our records."
	// The framework's key may hold a page of the application's.
	intendedKey     = "wheelhouse.intended"
	longestIntended = 512
	longestLogin    = 255
	// Attempts a minute. The network's limit slows one password tried on many
	// logins, and bounds what password hashing can cost.
	perLogin   = 5
	perNetwork = 30
)

// door is what signing in needs to know about the application.
type door struct {
	// Username is the column users sign in by.
	Username string
	// Remember is whether the user model can keep someone signed in.
	Remember bool
	// Guarded is whether a request guard signs in instead of the session.
	Guarded bool
}

func newDoor[U auth.Authenticatable](stack web.Stack) door {
	session, _ := security.Find[auth.Session[U]](stack)
	_, guarded := security.Find[auth.RequestGuard[U]](stack)
	out := door{Username: cmp.Or(session.Username, "email"), Guarded: guarded}
	if model, err := meta.Of(reflect.TypeFor[U]()); err == nil {
		_, out.Remember = model.Column("remember_token")
	}

	return out
}

// signInFields is what the sign-in page's form shows.
type signInFields struct {
	Action, Label   string
	Email, Remember bool
}

type signInForm struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
	label    string
}

func (f *signInForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Login, rule.Required, rule.Max(longestLogin)).Label(f.label),
		rule.Field(&f.Password, rule.Required, rule.Max(255)),
	)
}

func (p *Panel[U]) signInPage(r *web.Request) *web.Response {
	if auth.Check(r) {
		return web.Redirect(p.cfg.Path)
	}
	switch p.gate.signInWith(r) {
	case applicationsPage:
		return web.Fail(auth.ErrUnauthenticated)
	case nowhere:
		return web.Abort(http.StatusNotFound)
	}

	view := p.frame().page(r)
	view.Title = lang.Get(r, "Sign in") + " · " + p.cfg.Brand.Name
	// Such as why a two-factor challenge sent the person back here.
	view.Status, _ = r.Session().Value[string]("status")
	view.SignIn = &signInFields{
		Action: p.cfg.Path + "/login", Label: lang.Get(r, heading(p.gate.door.Username)),
		Email: p.gate.door.Username == "email", Remember: p.gate.door.Remember,
	}

	return web.View("wheelhouse::login", view)
}

// The panel signs in only someone it would let in.
func (p *Panel[U]) signIn(r *web.Request) *web.Response {
	if p.gate.signInWith(r) != ownPage {
		return web.Abort(http.StatusNotFound)
	}

	form := signInForm{label: strings.ToLower(lang.Get(r, heading(p.gate.door.Username)))}
	if err := r.ValidateInto(&form); err != nil {
		if invalid, ok := errors.AsType[*web.InputError](err); ok {
			return p.again(invalid, form.Login)
		}

		return web.Fail(err)
	}
	if !readable(form.Login) {
		return p.refused(r, mismatch, form.Login)
	}
	login := form.Login
	if p.gate.door.Username == "email" {
		login = strings.ToLower(login)
	}

	remember := form.Remember && p.gate.door.Remember

	if err := attempt(r, login); err != nil {
		tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err)
		if !ok {
			return web.Fail(err)
		}
		announce(r, auth.LoginThrottled{Login: login, IP: r.IP(), RetryAfter: tooMany.RetryAfter})

		return p.again(tooMany.On("login", wait(r, tooMany.RetryAfter)), form.Login)
	}
	announce(r, auth.AttemptingLogin{Login: login, Remember: remember})

	user, err := auth.Validate[U](r, login, form.Password)
	if err != nil {
		// The framework counts too, and has already announced it.
		if limited, ok := errors.AsType[*web.Error](err); ok && limited.Status == http.StatusTooManyRequests {
			return p.again(&web.InputError{Fields: validation.Errors{{Field: "login", Messages: []string{limited.Message}}}}, form.Login)
		}
		// Laravel Go's next release answers a wrong password with an input error
		// that wraps its cause. Any other error isn't about the password.
		if invalid, ok := errors.AsType[*web.InputError](err); !ok || errors.Unwrap(invalid) == nil {
			return web.Fail(err)
		}
	}
	if user == nil {
		announce(r, auth.LoginFailed[U]{Login: login})

		return p.refused(r, mismatch, form.Login)
	}

	var denial *auth.Denial
	switch err := auth.Authorize(auth.WithUser(r, user), p.cfg.CanAccess); {
	case errors.As(err, &denial):
		announce(r, auth.LoginFailed[U]{User: user, Login: login})

		return p.refused(r, closed, form.Login)
	case err != nil:
		return web.Fail(err)
	}

	err = auth.LoginWithTwoFactor(r, user, remember)
	challenged := errors.Is(err, auth.ErrTwoFactorRequired)
	if err != nil && !challenged {
		return web.Fail(err)
	}
	// The password was right, so a cache that fails here is only reported.
	if err := rate.Clear(r, limitKey(login, r.IPNetwork())); err != nil {
		r.Report(err)
	}
	if challenged {
		// The application's challenge page returns to the intended page.
		r.Session().Put(meta.IntendedKey, p.returnTo(r))

		return web.Fail(auth.ErrTwoFactorRequired)
	}

	return web.Redirect(p.returnTo(r))
}

func (p *Panel[U]) signOut(r *web.Request) *web.Response {
	if p.gate.door.Guarded {
		return web.Abort(http.StatusNotFound)
	}
	if auth.Check(r) {
		// Both forget this device. Logout also changes the remember token, which
		// ends "Keep me signed in" everywhere else.
		out := auth.Logout
		if !p.gate.door.Remember {
			out = auth.LogoutCurrentDevice
		}
		if err := out(r); err != nil {
			return web.Fail(err)
		}
	}

	// The browser holds a form to this site, redirects included, and the
	// application's login page may lead to another one. So it is a link.
	if p.gate.signInWith(r) == applicationsPage {
		view := p.frame().page(r)
		view.Title = lang.Get(r, "You've signed out.")
		view.SignInAgain = p.cfg.Path + "/login"

		return web.View("wheelhouse::notice", view)
	}

	return web.Redirect(p.cfg.Path + "/login")
}

func (p *Panel[U]) refused(r *web.Request, message, login string) *web.Response {
	return p.again(&web.InputError{Fields: validation.Errors{{Field: "login", Messages: []string{lang.Get(r, message)}}}}, login)
}

// again shows the page with the errors. It names the page, so that it doesn't
// depend on the browser sending where it came from.
func (p *Panel[U]) again(invalid *web.InputError, login string) *web.Response {
	res := web.Redirect(p.cfg.Path + "/login").WithErrors(invalid)
	// Text the session can't hold would lose the message with it.
	if readable(login) && utf8.RuneCountInString(login) <= longestLogin {
		res = res.WithInput()
	}

	return res
}

// attempt counts against the login's limit first, so that an attempt it refuses
// doesn't use up the network's.
func attempt(r *web.Request, login string) error {
	if _, err := rate.Attempt(r, limitKey(login, r.IPNetwork()), rate.PerMinute(perLogin)); err != nil {
		return err
	}
	_, err := rate.Attempt(r, "wheelhouse:network:"+r.IPNetwork(), rate.PerMinute(perNetwork))

	return err
}

// The cache never holds what was typed as a login.
func limitKey(login, network string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(str.ASCII(strings.TrimSpace(login))) + "|" + network))

	return "wheelhouse:login:" + hex.EncodeToString(sum[:])
}

// The framework's own words, as for mismatch.
func wait(r *web.Request, retryAfter time.Duration) string {
	seconds := max(int(math.Ceil(retryAfter.Seconds())), 1)

	return lang.Choice(r, seconds, "Too many login attempts. Please try again in :seconds second.",
		"Too many login attempts. Please try again in :seconds seconds.", "seconds", seconds)
}

// announce lets the application's listeners hear of an attempt, as they would
// from auth.Attempt. A listener that fails doesn't stop signing in.
func announce[E any](r *web.Request, occurred E) {
	if err := event.Dispatch(r, occurred); err != nil {
		r.Report(err)
	}
}

// remember keeps the page a guest asked for, or forgets the one before it.
func remember(r *web.Request) {
	if r.Method != http.MethodGet {
		return
	}
	if page := r.URL.RequestURI(); len(page) <= longestIntended {
		r.Session().Put(intendedKey, page)
	} else {
		r.Session().Forget(intendedKey)
	}
}

// returnTo is the page asked for before signing in, if it is the panel's.
func (p *Panel[U]) returnTo(r *web.Request) string {
	page, _ := r.Session().Pull[string](intendedKey)
	rest, inside := strings.CutPrefix(page, p.cfg.Path)
	if inside && (rest == "" || rest[0] == '/' || rest[0] == '?') {
		return page
	}

	return p.cfg.Path
}

func readable(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, unicode.IsControl)
}

// heading names a column as a label does: "user_name" is "User name".
func heading(column string) string {
	words := strings.ReplaceAll(column, "_", " ")
	if words == "" {
		return words
	}

	return strings.ToUpper(words[:1]) + words[1:]
}
