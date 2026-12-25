package wheelhouse

import (
	"cmp"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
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

	view := p.frame().page(r)
	view.Title = lang.Get(r, "Sign in") + " · " + p.cfg.Brand.Name
	view.SignIn = &signInFields{
		Action: p.cfg.Path + "/login", Label: lang.Get(r, heading(p.door.Username)),
		Email: p.door.Username == "email", Remember: p.door.Remember,
	}

	return web.View("wheelhouse::login", view)
}

// The panel signs in only someone it would let in.
func (p *Panel[U]) signIn(r *web.Request) *web.Response {
	form := signInForm{label: strings.ToLower(lang.Get(r, heading(p.door.Username)))}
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
	if p.door.Username == "email" {
		login = strings.ToLower(login)
	}

	user, err := auth.Validate[U](r, login, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return p.refused(r, mismatch, form.Login)
	}

	var denial *auth.Denial
	switch err := auth.Authorize(auth.WithUser(r, user), p.cfg.CanAccess); {
	case errors.As(err, &denial):
		return p.refused(r, closed, form.Login)
	case err != nil:
		return web.Fail(err)
	}

	if err := auth.Login(r, user, form.Remember && p.door.Remember); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(p.returnTo(r))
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
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

// heading names a column as a label does: "user_name" is "User name".
func heading(column string) string {
	words := strings.ReplaceAll(column, "_", " ")
	if words == "" {
		return words
	}

	return strings.ToUpper(words[:1]) + words[1:]
}
