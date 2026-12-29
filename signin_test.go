package wheelhouse_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

const (
	password = "secret-pass"
	mismatch = "These credentials do not match our records."
	noAccess = "You don&#39;t have access to this panel."
)

var csrfValue = regexp.MustCompile(`name="_token" value="([^"]*)"`)

func hashed(t *testing.T, client *laraveltest.Client) string {
	t.Helper()

	out, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func account(t *testing.T, client *laraveltest.Client, email string, admin bool) testapp.User {
	t.Helper()

	user := testapp.User{Name: "Ana", Email: email, Password: hashed(t, client), IsAdmin: admin}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

// enter posts the sign-in form. extra holds more names and values.
func enter(client *laraveltest.Client, login, password string, extra ...string) *webtest.Response {
	form := url.Values{"login": {login}, "password": {password}}
	for i := 0; i+1 < len(extra); i += 2 {
		form.Set(extra[i], extra[i+1])
	}

	return client.WithoutRedirects().WithHeader("Sec-Fetch-Site", "same-origin").Post("/admin/login", form)
}

func TestAGuestSignsInAndReturnsToThePage(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	ana := account(t, client, "ana@example.com", true)

	client.WithoutRedirects().Get("/admin/posts?page=2").AssertRedirect("/admin/login")
	page := client.Get("/admin/login")
	page.AssertOK().AssertSeeHTML(`<h1`).AssertSee("Sign in").AssertDontSee("<script")
	secured(t, page)

	enter(client, " Ana@Example.com ", password).AssertRedirect("/admin/posts?page=2").AssertAuthenticatedAs(&ana)
	client.Get("/admin").AssertOK()
	client.WithoutRedirects().Get("/admin/login").AssertRedirect("/admin")
}

func TestAWrongPasswordAndAnUnknownLoginLookTheSame(t *testing.T) {
	t.Parallel()

	shown := func(login, secret string) string {
		client := serve(t, open)
		account(t, client, "ana@example.com", true)
		client.Get("/admin/login")

		enter(client, login, secret).AssertRedirect("/admin/login").AssertGuest()
		page := client.Get("/admin/login")
		page.AssertOK().AssertSee(mismatch).AssertSee(`value="` + login + `"`).AssertDontSee(secret)

		out := strings.ReplaceAll(page.Body, login, "LOGIN")
		out = csrfValue.ReplaceAllString(out, "TOKEN")

		return htmlNonce.ReplaceAllString(out, "NONCE")
	}

	if wrong, unknown := shown("ana@example.com", "not-the-one"), shown("bob@example.com", password); wrong != unknown {
		t.Fatalf("the pages differ:\n%s\n%s", wrong, unknown)
	}
}

func TestSigningInWithoutAccessIsRefused(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", false)
	events := eventtest.New(client)
	client.Get("/admin/login")

	enter(client, "ana@example.com", password).AssertRedirect("/admin/login").AssertGuest()

	client.Get("/admin/login").AssertSee(noAccess)
	if got := events.Dispatched[auth.LoggedIn[testapp.User]](); len(got) != 0 {
		t.Errorf("signed in %d times", len(got))
	}
}

func TestAnAbilityThatFailsNeverSignsIn(t *testing.T) {
	t.Parallel()

	down := errors.New("db down")
	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return down }
	}, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	account(t, client, "ana@example.com", true)

	enter(client, "ana@example.com", password).AssertInternalServerError().AssertReported(down).AssertGuest()
}

func TestAClosedPanelHasNoSignInPage(t *testing.T) {
	t.Parallel()

	closed := serve(t, func(*settings) {})
	account(t, closed, "ana@example.com", true)
	closed.Get("/admin/login").AssertForbidden().AssertDontSee("<form")
	enter(closed, "ana@example.com", password).AssertForbidden().AssertGuest()

	broken := serve(t, open, withMiddleware(func(m *laravel.Middleware) { m.Remove(middleware.EncryptCookies{}) }))
	broken.Get("/admin/login").AssertInternalServerError().AssertDontSee("<form")
}

func TestSigningInNeedsTheSameSite(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)

	client.WithHeader("Sec-Fetch-Site", "cross-site").
		Post("/admin/login", url.Values{"login": {"ana@example.com"}, "password": {password}}).
		AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch").AssertGuest()

	excluded := serve(t, open, withMiddleware(func(m *laravel.Middleware) {
		m.Web.Remove(middleware.ValidateCSRFToken{})
		m.Web.Append(middleware.ValidateCSRFToken{Except: []string{"admin/*"}})
	}))
	account(t, excluded, "ana@example.com", true)
	enter(excluded, "ana@example.com", password).AssertInternalServerError().AssertGuest()
}

func TestAPageLeftOpenStillSignsIn(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	ana := account(t, client, "ana@example.com", true)

	enter(client, "ana@example.com", password).AssertRedirect("/admin").AssertAuthenticatedAs(&ana)
}

// The framework keeps the last address in the session too, so a cookie has no
// room for a second copy of a long one.
func TestALongAddressDoesNotOverflowACookieSession(t *testing.T) {
	t.Parallel()

	client := serve(t, open, laraveltest.Env(map[string]string{"SESSION_DRIVER": "cookie"}))
	account(t, client, "ana@example.com", true)
	client.WithoutRedirects().Get("/admin/posts?page=2").AssertRedirect("/admin/login")

	client.WithoutRedirects().Get("/admin/posts?q=" + strings.Repeat("a", 1200)).AssertRedirect("/admin/login")
	client.Get("/admin/login").AssertOK()

	enter(client, "ana@example.com", password).AssertAuthenticated()
}

func TestALongAddressForgetsTheEarlierOne(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)
	client.WithoutRedirects().Get("/admin/posts?page=2").AssertRedirect("/admin/login")
	client.WithoutRedirects().Get("/admin/posts?q=" + strings.Repeat("a", 600)).AssertRedirect("/admin/login")

	enter(client, "ana@example.com", password).AssertRedirect("/admin")
}

var intendedRoutes = laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
	options.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/host/intend", func(r *web.Request) *web.Response {
			r.Session().Put("url.intended", "/host")

			return web.Text("kept")
		})
		route.Get("/host/intended", func(r *web.Request) *web.Response {
			value, _ := r.Session().Value[string]("url.intended")

			return web.Text(value)
		})
		route.Get("/host/session", func(r *web.Request) *web.Response { return web.Text(r.Session().ID()) })
	}
})

func TestTheApplicationsIntendedPageIsLeftAlone(t *testing.T) {
	t.Parallel()

	client := serve(t, open, intendedRoutes)
	account(t, client, "ana@example.com", true)
	client.Get("/host/intend")
	client.WithoutRedirects().Get("/admin/posts").AssertRedirect("/admin/login")

	enter(client, "ana@example.com", password).AssertRedirect("/admin/posts")

	if got := client.Get("/host/intended").Body; got != "/host" {
		t.Errorf("got %q", got)
	}
}

func TestBrokenTextIsAnOrdinaryRefusal(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)

	for name, login := range map[string]string{
		"a NUL byte": "a\x00b", "broken UTF-8": "a\xffb",
		"a tab": "a\tb", "a line break": "a\r\nb", "a terminal escape": "a\x1b[31mb",
	} {
		client.Get("/admin/login")
		enter(client, login, password).AssertRedirect("/admin/login").AssertGuest()
		if page := client.Get("/admin/login"); page.Status != http.StatusOK || !strings.Contains(page.Body, mismatch) {
			t.Errorf("%s: got %d: %s", name, page.Status, page.Body)
		}
	}

	enter(client, strings.Repeat("a", 10_000), password).AssertRedirect("/admin/login").AssertGuest()
	client.Get("/admin/login").AssertSee("The email field must not be greater than 255 characters.")
}

func TestTheLoginColumnIsTheApplications(t *testing.T) {
	t.Parallel()

	client := serve(t, open, withMiddleware(func(m *laravel.Middleware) {
		m.Web.Append(auth.Session[testapp.User]{Username: "name"})
	}))
	account(t, client, "ana@example.com", true)

	page := client.Get("/admin/login")
	page.AssertSee(">Name</label>").AssertSee(`type="text"`).AssertDontSee(`type="email"`)

	enter(client, "Ana", password).AssertRedirect("/admin").AssertAuthenticated()
}

// member is a user without a remember_token column.
type member struct {
	model.Model
	ID       int64
	Name     string
	Email    string
	Password string
	IsAdmin  bool
}

func (member) TableName() string         { return "users" }
func (m member) AuthIdentifier() string  { return strconv.FormatInt(m.ID, 10) }
func (m member) AuthPassword() string    { return m.Password }
func (member) AuthRememberToken() string { return "" }

func forMembers(t *testing.T) (*laraveltest.Client, member) {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[member]) {
		cfg.CanAccess = func(context.Context, *member) error { return nil }
	}))
	user := member{Name: "Ana", Email: "ana@example.com", Password: hashed(t, client)}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return client, user
}

func TestKeepMeSignedIn(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		extra []string
		kept  bool
	}{
		"ticked":   {[]string{"remember", "1"}, true},
		"unticked": {nil, false},
	} {
		client := serve(t, open)
		account(t, client, "ana@example.com", true)
		client.Get("/admin/login").AssertSee("Keep me signed in").AssertSee(`name="remember"`)

		res := enter(client, "ana@example.com", password, test.extra...)
		if test.kept {
			res.AssertCookiePresent("remember_web")
		} else {
			res.AssertCookieMissing("remember_web")
		}

		// The session is over by then.
		after := client.Travel(3 * time.Hour).WithoutRedirects().Get("/admin")
		if want := map[bool]int{true: http.StatusOK, false: http.StatusFound}[test.kept]; after.Status != want {
			t.Errorf("%s: got %d, want %d", name, after.Status, want)
		}
	}

	client, user := forMembers(t)
	client.Get("/admin/login").AssertSee("Sign in").AssertDontSee("Keep me signed in").AssertDontSee(`name="remember"`)
	enter(client, "ana@example.com", password, "remember", "1").
		AssertRedirect("/admin").AssertCookieMissing("remember_web").AssertAuthenticatedAs(&user)
}

func TestTheSessionChangesOnSigningIn(t *testing.T) {
	t.Parallel()

	client := serve(t, open, intendedRoutes)
	account(t, client, "ana@example.com", true)
	before := client.Get("/host/session").Body
	token := csrfValue.FindStringSubmatch(client.Get("/admin/login").Body)

	enter(client, "ana@example.com", password).AssertAuthenticated()

	after := client.Get("/host/session").Body
	if before == "" || before == after {
		t.Errorf("the session ID stayed %q", after)
	}
	if token == nil || strings.Contains(client.Get("/admin").Body, token[1]) {
		t.Errorf("the token %v was kept", token)
	}
}

func TestTheSignInPageIsTranslated(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"es.json": {Data: []byte(`{
			"Sign in":"Acceder","Email":"Correo","Password":"Clave","Keep me signed in":"Seguir dentro"}`)}}
	})
	client := serve(t, open, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "es"}))

	page := client.Get("/admin/login")

	page.AssertOK().AssertSee("Acceder").AssertSee("Correo").AssertSee("Clave").AssertSee("Seguir dentro").
		AssertDontSee("Sign in").AssertDontSee(">Email<").AssertDontSee("Password").AssertDontSee("Keep me")
}

func TestGuessingIsLimited(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)
	client.Freeze().Get("/admin/login")
	for range 5 {
		enter(client, "ana@example.com", "wrong").AssertGuest()
	}

	enter(client, "ANA@example.com", password).AssertRedirect("/admin/login").AssertGuest()
	client.Get("/admin/login").AssertSee("Too many login attempts.")

	enter(client.WithIP("203.0.113.7"), "ana@example.com", password).AssertAuthenticated()

	again := serve(t, open)
	account(t, again, "ana@example.com", true)
	again.Freeze()
	for range 5 {
		enter(again, "ana@example.com", "wrong")
	}
	enter(again.Travel(time.Minute), "ana@example.com", password).AssertAuthenticated()
}

func TestSigningInClearsTheCount(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)
	client.Freeze()
	guess := func() {
		for range 4 {
			enter(client, "ana@example.com", "wrong").AssertGuest()
		}
	}

	guess()
	enter(client, "ana@example.com", password).AssertAuthenticated()
	other := client.NewBrowser()
	for range 4 {
		enter(other, "ana@example.com", "wrong").AssertGuest()
	}

	enter(other, "ana@example.com", password).AssertAuthenticated()
}

func TestOnePasswordOnManyAccountsIsLimited(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)
	client.Freeze()
	first := client.WithIP("2001:db8:1:2::1")
	for i := range 30 {
		enter(first, fmt.Sprintf("user%d@example.com", i), password).AssertGuest()
	}

	enter(first, "ana@example.com", password).AssertGuest()
	client.Get("/admin/login").AssertSee("Too many login attempts.")
	enter(client.WithIP("2001:db8:1:2::2"), "ana@example.com", password).AssertGuest()
	enter(client.WithIP("2001:db8:1:3::1"), "ana@example.com", password).AssertAuthenticated()
}

// An attempt the login's limit refuses doesn't use up the network's.
func TestARefusedAttemptIsNotCountedForTheNetwork(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)
	client.Freeze()
	for range 40 {
		enter(client, "bob@example.com", "wrong")
	}

	enter(client, "ana@example.com", password).AssertAuthenticated()
}

func TestARefusalForNoAccessCounts(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", false)
	client.Freeze().Get("/admin/login")
	for range 5 {
		enter(client, "ana@example.com", password).AssertGuest()
	}

	enter(client, "ana@example.com", password).AssertGuest()

	client.Get("/admin/login").AssertSee("Too many login attempts.").AssertDontSee(noAccess)
}

func TestTheCacheNeverHoldsTheLogin(t *testing.T) {
	t.Parallel()

	key := wheelhouse.LimitKey("ana@example.com", "203.0.113.7")

	if strings.Contains(key, "ana") {
		t.Errorf("the key %q holds the login", key)
	}
	if other := wheelhouse.LimitKey(" ANA@example.com ", "203.0.113.7"); other != key {
		t.Errorf("got %q and %q", key, other)
	}
	if other := wheelhouse.LimitKey("ana@example.com", "198.51.100.1"); other == key {
		t.Error("two networks share a count")
	}
	if long := wheelhouse.LimitKey(strings.Repeat("é", 255), "203.0.113.7"); len(long) > 100 {
		t.Errorf("the key is %d bytes", len(long))
	}
}

func TestTheApplicationHearsOfFailures(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", true)
	member := testapp.User{Name: "Bo", Email: "bo@example.com", Password: hashed(t, client)}
	if err := model.Create(client.Context(), &member); err != nil {
		t.Fatal(err)
	}
	events := eventtest.New(client)
	client.Freeze()

	enter(client, "Ana@example.com", "wrong")
	enter(client, "bo@example.com", password)
	for range 5 {
		enter(client, "ana@example.com", "wrong")
	}

	failed := events.Dispatched[auth.LoginFailed[testapp.User]]()
	if len(failed) != 6 {
		t.Fatalf("got %d failures", len(failed))
	}
	if failed[0].Login != "ana@example.com" || failed[0].User != nil {
		t.Errorf("a wrong password: got %+v", failed[0])
	}
	if failed[1].User == nil || failed[1].User.Email != "bo@example.com" {
		t.Errorf("a refused user: got %+v", failed[1])
	}
	throttled := events.Dispatched[auth.LoginThrottled]()
	if len(throttled) != 1 || throttled[0].Login != "ana@example.com" || throttled[0].IP == "" || throttled[0].RetryAfter <= 0 {
		t.Errorf("got %+v", throttled)
	}
	if got := events.Dispatched[auth.AttemptingLogin](); len(got) != 6 {
		t.Errorf("got %d attempts", len(got))
	}
}

func TestAListenerThatFailsChangesNothing(t *testing.T) {
	t.Parallel()

	down := errors.New("the log is full")
	client := serve(t, open, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Listeners = []laravel.Listener{
			laravel.Listen(func(context.Context, auth.AttemptingLogin) error { return down }),
		}
	}))
	account(t, client, "ana@example.com", true)

	enter(client, "ana@example.com", password).AssertReported(down).AssertAuthenticated()
}

// theirLogin is an application with a route named login of its own.
var theirLogin = laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
	options.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/login", func(*web.Request) *web.Response { return web.Text("the application's login") }).Name("login")
		route.Middleware(auth.Session[testapp.User]{}).Get("/host/enter", func(r *web.Request) *web.Response {
			user, err := model.Query[testapp.User]().Where("email", "=", "ana@example.com").First(r)
			if err == nil {
				err = auth.Login(r, &user, false)
			}
			if err != nil {
				return web.Fail(err)
			}

			return auth.RedirectIntended("/")
		})
	}
})

func TestTheApplicationsLoginPageComesFirst(t *testing.T) {
	t.Parallel()

	client := serve(t, open, theirLogin)
	account(t, client, "ana@example.com", true)

	client.WithoutRedirects().Get("/admin/posts?page=2").AssertRedirect("/login")
	client.Get("/admin/api/v1/meta").AssertUnauthorized()
	enter(client, "ana@example.com", password).AssertNotFound().AssertGuest()
	res := client.WithoutRedirects().Get("/host/enter")
	if to := res.Header.Get("Location"); !strings.HasSuffix(to, "/admin/posts?page=2") {
		t.Errorf("returned to %q", to)
	}

	client.WithoutRedirects().Get("/admin/login").AssertRedirect("/admin")
	client.NewBrowser().WithoutRedirects().Get("/admin/login").AssertRedirect("/login")
}

func TestOwnSignInUsesThePanelsPage(t *testing.T) {
	t.Parallel()

	client := serve(t, func(cfg *settings) {
		open(cfg)
		cfg.OwnSignIn = true
	}, theirLogin)
	account(t, client, "ana@example.com", true)

	client.WithoutRedirects().Get("/admin/posts").AssertRedirect("/admin/login")
	client.Get("/admin/login").AssertOK().AssertSee(`name="password"`)
	enter(client, "ana@example.com", password).AssertRedirect("/admin/posts").AssertAuthenticated()
}

func TestARequestGuardKeepsTheNotice(t *testing.T) {
	t.Parallel()

	client := serve(t, open, withMiddleware(func(m *laravel.Middleware) {
		m.Web.Append(auth.Via(func(*web.Request) (*testapp.User, error) { return nil, nil }).Optional())
	}))
	account(t, client, "ana@example.com", true)

	res := client.WithoutRedirects().Get("/admin")
	res.AssertUnauthorized().AssertSee("Sign in to the application to open this panel.")
	secured(t, res)
	client.Get("/admin/login").AssertNotFound()
	enter(client, "ana@example.com", password).AssertNotFound().AssertGuest()
}

func signOut(client *laraveltest.Client) *webtest.Response {
	return client.WithoutRedirects().WithHeader("Sec-Fetch-Site", "same-origin").Post("/admin/logout", nil)
}

func TestSigningOut(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	ana := account(t, client, "ana@example.com", true)
	in := enter(client, "ana@example.com", password, "remember", "1")
	kept := in.Cookie("remember_web")
	if kept == nil {
		t.Fatal("no remember cookie")
	}

	signOut(client).AssertRedirect("/admin/login").AssertCookieExpired("remember_web").AssertGuest()
	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login")

	stolen := client.NewBrowser()
	stolen.SetCookie("remember_web", kept.Value)
	stolen.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login")
	var after testapp.User
	if err := stored(client, &after, ana.ID); err != nil || after.AuthRememberToken() == "" {
		t.Errorf("the token wasn't changed: %q, %v", after.AuthRememberToken(), err)
	}
}

func stored(client *laraveltest.Client, into *testapp.User, id int64) error {
	found, err := model.Query[testapp.User]().Where("id", "=", id).First(client.Context())
	*into = found

	return err
}

func TestSigningOutWithoutARememberColumn(t *testing.T) {
	t.Parallel()

	client, user := forMembers(t)
	enter(client, "ana@example.com", password).AssertAuthenticatedAs(&user)

	signOut(client).AssertRedirect("/admin/login").AssertGuest()
}

func TestSigningOutNeedsAPostFromThisSite(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	ana := account(t, client, "ana@example.com", true)
	enter(client, "ana@example.com", password)

	client.Get("/admin/logout").AssertAuthenticatedAs(&ana)
	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/admin/logout", nil).
		AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	client.Get("/admin").AssertOK().AssertAuthenticatedAs(&ana)
}

func TestAGuestSigningOutIsSentToSignIn(t *testing.T) {
	t.Parallel()

	client := serve(t, open)

	signOut(client).AssertRedirect("/admin/login").AssertGuest()
}

func TestARefusedUserCanSignOut(t *testing.T) {
	t.Parallel()

	client := signedIn(t, serve(t, open), false)

	page := client.Get("/admin")
	page.AssertForbidden().AssertSee("Signed in as Ana (ana@example.com).").
		AssertSee(`action="/admin/logout"`).AssertSee(`name="_token"`).AssertSee("Sign out")
	secured(t, page)
	signOut(client).AssertRedirect("/admin/login").AssertGuest()

	hidden := signedIn(t, serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return auth.DenyAsNotFound() }
	}), false)
	hidden.Get("/admin").AssertNotFound().AssertDontSee("Sign out")
}

// A form may only lead to this site, and the application's login page may lead
// to another one, so signing out doesn't redirect there.
func TestSigningOutBesideTheApplicationsLoginPage(t *testing.T) {
	t.Parallel()

	client := serve(t, open, theirLogin)
	account(t, client, "ana@example.com", true)
	client.Get("/host/enter")
	client.Get("/admin").AssertOK()

	res := signOut(client)

	res.AssertOK().AssertGuest().AssertSee("You&#39;ve signed out.").AssertSeeHTML(`<a href="/admin/login"`)
	secured(t, res)
}

// guard reads the user from the database on every request, as a token would name one.
var guard = withMiddleware(func(m *laravel.Middleware) {
	m.Web.Append(auth.Via(func(r *web.Request) (*testapp.User, error) {
		users, err := model.Query[testapp.User]().Limit(1).Get(r)
		if err != nil || len(users) == 0 {
			return nil, err
		}

		return &users[0], nil
	}).Optional())
})

func TestBehindARequestGuardThereIsNoSignOut(t *testing.T) {
	t.Parallel()

	client := serve(t, open, guard)
	account(t, client, "ana@example.com", false)

	client.Get("/admin").AssertForbidden().AssertDontSee("Sign out").AssertDontSee("<form")
	signOut(client).AssertNotFound()
}

func TestThePageKnowsWhereToSignInAndOut(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		with            []laraveltest.Option
		signIn, signOut string
	}{
		"the panel's page":                  {nil, "/admin/login", "/admin/logout"},
		"the application's page":            {[]laraveltest.Option{theirLogin}, "/admin/login", "/admin/logout"},
		"a request guard":                   {[]laraveltest.Option{guard}, "", ""},
		"a request guard with a login page": {[]laraveltest.Option{guard, theirLogin}, "/admin/login", ""},
	} {
		client := serve(t, open, test.with...)
		user := account(t, client, "ana@example.com", true)

		got := onPage(t, client.ActingAs(&user).Get("/admin").Body)

		if got.SignIn != test.signIn || got.SignOut != test.signOut {
			t.Errorf("%s: got %q and %q", name, got.SignIn, got.SignOut)
		}
	}
}

func TestTheApplicationCanReplaceTheSignInPage(t *testing.T) {
	t.Parallel()

	theirs := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Views = fstest.MapFS{"vendor/wheelhouse/login.html": {Data: []byte(
			`<form action="{{.SignIn.Action}}">{{.Brand.Name}} {{.SignIn.Label}} {{.SignIn.Email}} {{.SignIn.Remember}}</form>`)}}
	})
	client := serve(t, func(cfg *settings) {
		open(cfg)
		cfg.Brand.Name = "Acme"
	}, theirs)

	client.Get("/admin/login").AssertOK().AssertSeeHTML(`<form action="/admin/login">Acme Email true true</form>`)
}

// enrolled is a user type that can have two-factor sign-in.
type enrolled struct {
	model.Model
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	IsAdmin       bool
	TwoFactor     *crypt.Encrypted[auth.TwoFactorCredentials]
}

func (enrolled) TableName() string { return "users" }

func (u enrolled) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

func (u enrolled) AuthPassword() string { return u.Password }

func (u enrolled) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u enrolled) TwoFactorAccount() string { return u.Email }

func (u enrolled) TwoFactorCredentials() *auth.TwoFactorCredentials {
	if u.TwoFactor == nil {
		return nil
	}

	return &u.TwoFactor.Value
}

// challengePages is an application that asks for the two-factor code.
var challengePages = laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
	options.Routes.Web = func(route *routing.Router, _ *config.Config) {
		signing := route.Middleware(auth.Session[enrolled]{})
		signing.Get("/two-factor-challenge", func(r *web.Request) *web.Response {
			user, err := auth.ChallengedUser[enrolled](r)
			switch {
			case err != nil:
				return web.Fail(err)
			case user == nil:
				return web.Text("nobody to ask")
			}

			return web.Text("a code for " + user.Email)
		}).Name("two-factor.challenge")
		signing.Post("/two-factor-challenge", func(r *web.Request) *web.Response {
			if err := auth.CompleteTwoFactorChallenge(r, r.PostFormValue("code")); err != nil {
				return web.Fail(err)
			}

			return auth.RedirectIntended("/elsewhere")
		})
	}
})

func serveEnrolled(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	panel := wheelhouse.New(func(cfg *wheelhouse.Config[enrolled]) {
		cfg.CanAccess = func(_ context.Context, user *enrolled) error { return auth.Allow(user.IsAdmin) }
	})

	return testapp.New(t, panel, with...)
}

// enrol creates a user who has confirmed two-factor sign-in.
func enrol(t *testing.T, client *laraveltest.Client, email string, admin bool) enrolled {
	t.Helper()

	credentials, err := auth.GenerateTwoFactorCredentials(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	secret := crypt.NewEncrypted(credentials)
	user := enrolled{Name: "Ana", Email: email, Password: hashed(t, client), IsAdmin: admin, TwoFactor: &secret}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

func answer(client *laraveltest.Client, code string) *webtest.Response {
	return client.WithoutRedirects().WithHeader("Sec-Fetch-Site", "same-origin").Post("/two-factor-challenge", url.Values{"code": {code}})
}

func TestAUserWithTwoFactorIsAskedForTheCode(t *testing.T) {
	t.Parallel()

	client := serveEnrolled(t, challengePages)
	enrol(t, client, "ana@example.com", true)

	enter(client, "ana@example.com", password).AssertRedirect("/two-factor-challenge").AssertGuest()

	client.Get("/two-factor-challenge").AssertSee("a code for ana@example.com")
	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login").AssertGuest()
}

func TestTheCodeLeadsBackToThePanel(t *testing.T) {
	t.Parallel()

	client := serveEnrolled(t, challengePages)
	user := enrol(t, client, "ana@example.com", true)
	client.Freeze().WithoutRedirects().Get("/admin/posts?page=2").AssertRedirect("/admin/login")
	enter(client, "ana@example.com", password).AssertRedirect("/two-factor-challenge")

	got := answer(client, user.TwoFactor.Value.CurrentCode(client.Context()))

	got.AssertRedirect("/admin/posts?page=2").AssertAuthenticated()
}

func TestAUserWithoutTwoFactorSignsInAsBefore(t *testing.T) {
	t.Parallel()

	client := serveEnrolled(t, challengePages)
	user := enrolled{Name: "Bo", Email: "bo@example.com", Password: hashed(t, client), IsAdmin: true}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	enter(client, "bo@example.com", password).AssertRedirect("/admin").AssertAuthenticated()
}

func TestARefusedUserIsNeverChallenged(t *testing.T) {
	t.Parallel()

	client := serveEnrolled(t, challengePages)
	enrol(t, client, "ana@example.com", false)

	enter(client, "ana@example.com", password).AssertRedirect("/admin/login").AssertGuest()

	client.Get("/admin/login").AssertSee(noAccess)
	client.Get("/two-factor-challenge").AssertSee("nobody to ask")
}

func TestWithoutAChallengePageTwoFactorNeverSignsIn(t *testing.T) {
	t.Parallel()

	client := serveEnrolled(t)
	enrol(t, client, "ana@example.com", true)

	enter(client, "ana@example.com", password).AssertStatus(http.StatusUnauthorized).AssertGuest()

	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login")
}

// guidePages are the challenge handlers as docs/sign-in.md has them, for an
// application whose only sign-in page is the panel's.
var guidePages = laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
	options.Routes.Web = func(route *routing.Router, _ *config.Config) {
		signing := route.Middleware(auth.Session[enrolled]{})
		signing.Get("/two-factor-challenge", challengeForm).Name("two-factor.challenge")
		signing.Post("/two-factor-challenge", challenge)
	}
})

func TestALapsedChallengeSaysToSignInAgain(t *testing.T) {
	t.Parallel()

	for name, returns := range map[string]func(*laraveltest.Client, string) *webtest.Response{
		"coming back to the page": func(client *laraveltest.Client, _ string) *webtest.Response {
			return client.WithoutRedirects().Get("/two-factor-challenge")
		},
		"sending a code": answer,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := serveEnrolled(t, guidePages)
			user := enrol(t, client, "ana@example.com", true)
			client.Freeze()
			enter(client, "ana@example.com", password).AssertRedirect("/two-factor-challenge")
			client.Travel(11 * time.Minute)

			got := returns(client, user.TwoFactor.Value.CurrentCode(client.Context()))

			got.AssertRedirect("/admin/login").AssertGuest()
			client.Get("/admin/login").AssertSee("Your login has expired. Please log in again.")
		})
	}
}

func TestKeepMeSignedInWaitsForTheCode(t *testing.T) {
	t.Parallel()

	client := serveEnrolled(t, challengePages)
	user := enrol(t, client, "ana@example.com", true)
	client.Freeze()

	enter(client, "ana@example.com", password, "remember", "1").AssertCookieMissing("remember_web")

	answer(client, user.TwoFactor.Value.CurrentCode(client.Context())).AssertCookiePresent("remember_web")
}

// refusing is an application's user provider that turns a login away in its
// own words.
type refusing struct{ auth.ModelUsers[testapp.User] }

func (refusing) FindForLogin(context.Context, string) (*testapp.User, error) {
	return nil, &web.InputError{Fields: validation.Errors{{Field: "email", Messages: []string{"Your account needs attention."}}}}
}

func TestAnApplicationsOwnRefusalIsNotAWrongPassword(t *testing.T) {
	t.Parallel()

	client := serve(t, open, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Users = []laravel.UserProvider{laravel.Users[testapp.User](refusing{})}
	}))
	client.Get("/admin/login")
	events := eventtest.New(client)

	enter(client, "ana@example.com", password).AssertRedirect("/admin/login").AssertGuest()

	client.Get("/admin/login").AssertDontSee("These credentials do not match our records.")
	if got := events.Dispatched[auth.LoginFailed[testapp.User]](); len(got) != 0 {
		t.Errorf("got %d failures", len(got))
	}
}

func TestTheFrameworksLimitReadsLikeOurs(t *testing.T) {
	t.Parallel()

	elsewhere := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Middleware(auth.Session[testapp.User]{}).Post("/host/check", func(r *web.Request) *web.Response {
				_, err := auth.Validate[testapp.User](r, "ana@example.com", "wrong")
				// Later releases answer a wrong password with an input error. The
				// limit's own answer holds one too, inside a *web.Error.
				_, limited := errors.AsType[*web.Error](err)
				_, wrong := errors.AsType[*web.InputError](err)
				if err != nil && (limited || !wrong) {
					return web.Fail(err)
				}

				return web.Text("checked")
			})
		}
	})
	client := serve(t, open, elsewhere)
	account(t, client, "ana@example.com", true)
	client.Freeze().Get("/admin/login")
	for range 5 {
		client.WithHeader("Sec-Fetch-Site", "same-origin").Post("/host/check", nil).AssertSee("checked")
	}
	events := eventtest.New(client)

	enter(client, "ana@example.com", password).AssertRedirect("/admin/login").AssertGuest()

	client.Get("/admin/login").AssertSee("Too many login attempts.")
	if got := events.Dispatched[auth.LoginThrottled](); len(got) != 1 {
		t.Errorf("got %d throttle events, want 1", len(got))
	}
}

// asTheQueryAnswers passes a missing row's error on, as the framework's guide
// has a provider do.
type asTheQueryAnswers struct{ auth.ModelUsers[testapp.User] }

func (asTheQueryAnswers) FindForLogin(ctx context.Context, email string) (*testapp.User, error) {
	user, err := model.Query[testapp.User]().WhereEq("email", email).First(ctx)

	return &user, err
}

func TestAProviderMayPassAMissingRowOn(t *testing.T) {
	t.Parallel()

	client := serve(t, open, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Users = []laravel.UserProvider{laravel.Users[testapp.User](asTheQueryAnswers{})}
	}))
	account(t, client, "ana@example.com", true)
	client.Get("/admin/login")

	enter(client, "nobody@example.com", password).AssertRedirect("/admin/login").AssertGuest()
	client.Get("/admin/login").AssertSee("These credentials do not match our records.")
	enter(client, "ana@example.com", password).AssertRedirect("/admin").AssertAuthenticated()
}

func TestTheGuidesProvidersKeepThemOut(t *testing.T) {
	t.Parallel()

	for what, guide := range map[string]struct {
		users  auth.Users[suspendable]
		column string
	}{
		"a suspended user":    {suspendedOut{}, "suspended_at"},
		"a user in the trash": {trashedOut{}, "deleted_at"},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()

			keptOut(t, guide.users, guide.column)
		})
	}
}

func keptOut(t *testing.T, users auth.Users[suspendable], column string) {
	t.Helper()

	panel := wheelhouse.New(func(cfg *wheelhouse.Config[suspendable]) {
		cfg.CanAccess = func(context.Context, *suspendable) error { return nil }
	})
	client := testapp.New(t, panel, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Users = []laravel.UserProvider{laravel.Users[suspendable](users)}
	}))
	ana := suspendable{Name: "Ana", Email: "ana@example.com", Password: hashed(t, client)}
	if err := model.Create(client.Context(), &ana); err != nil {
		t.Fatal(err)
	}
	client.Get("/admin/login")
	kept := enter(client, "ana@example.com", password, "remember", "1").AssertAuthenticated().Cookie("remember_web")
	if kept == nil {
		t.Fatal("no remember cookie")
	}
	client.Get("/admin").AssertOK()

	out := db.Values{column: date.Now(client.Context())}
	if _, err := db.Table("users").WhereEq("id", ana.ID).Update(client.Context(), out); err != nil {
		t.Fatal(err)
	}

	// A password reset looks the user up by email.
	if _, err := users.FindByEmail(client.Context(), "ana@example.com"); !db.IsNotFound(err) {
		t.Errorf("found by email: %v", err)
	}
	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login")
	remembered := client.NewBrowser()
	remembered.SetCookie("remember_web", kept.Value)
	remembered.WithoutRedirects().Get("/admin").AssertRedirect("/admin/login")
	client.Get("/admin/login")
	enter(client, "ana@example.com", password).AssertRedirect("/admin/login").AssertGuest()
	client.Get("/admin/login").AssertSee("These credentials do not match our records.")
}
