package wheelhouse_test

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func adminsOnly(_ context.Context, user *testapp.User) error { return auth.Allow(user.IsAdmin) }

func open(cfg *settings) { cfg.CanAccess = adminsOnly }

func serve(t *testing.T, configure func(*settings), with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return testapp.New(t, wheelhouse.New(configure), with...)
}

func signedIn(t *testing.T, client *laraveltest.Client, admin bool) *laraveltest.Client {
	t.Helper()

	user := testapp.User{Name: "Ana", Email: "ana@example.com", IsAdmin: admin}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return client.ActingAs(&user)
}

// withMiddleware changes the application's middleware, as bootstrap/app.go can.
func withMiddleware(change func(m *laravel.Middleware)) laraveltest.Option {
	return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Middleware = func(m *laravel.Middleware, _ *config.Config) { change(m) }
	})
}

// withHostRoute adds a route of the application's own.
var withHostRoute = laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
	options.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/host", func(*web.Request) *web.Response { return web.Text("host") })
	}
})

var (
	policyNonce = regexp.MustCompile(`'nonce-([A-Za-z0-9+/=_-]+)'`)
	htmlNonce   = regexp.MustCompile(`nonce="([^"]*)"`)
)

// secured checks the headers every panel response carries, and returns the
// response's nonce.
func secured(t *testing.T, res *webtest.Response) string {
	t.Helper()

	found := policyNonce.FindStringSubmatch(res.Header.Get("Content-Security-Policy"))
	if found == nil {
		t.Fatalf("status %d has no policy with a nonce: %q", res.Status, res.Header.Get("Content-Security-Policy"))
	}
	nonce := found[1]

	for name, want := range map[string]string{
		"Content-Security-Policy": "default-src 'none'; script-src 'nonce-" + nonce + "' 'strict-dynamic'; style-src 'self' 'nonce-" + nonce + "'; " +
			"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'; object-src 'none'",
		"X-Frame-Options":            "DENY",
		"X-Content-Type-Options":     "nosniff",
		"Referrer-Policy":            "same-origin",
		"Cross-Origin-Opener-Policy": "same-origin",
		"Permissions-Policy":         "camera=(), geolocation=(), microphone=()",
		"Cache-Control":              "no-store",
	} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("status %d: %s is %q, want %q", res.Status, name, got, want)
		}
	}

	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		inPage := htmlNonce.FindAllStringSubmatch(res.Body, -1)
		if len(inPage) == 0 {
			t.Errorf("status %d: the page carries no nonce", res.Status)
		}
		for _, match := range inPage {
			if match[1] != nonce {
				t.Errorf("status %d: the page's nonce %q isn't the header's %q", res.Status, match[1], nonce)
			}
		}
		if strings.Contains(res.Body, " style=") {
			t.Errorf("status %d: the page has an inline style", res.Status)
		}
	}

	return nonce
}

func TestAPanelWithoutCanAccessIsClosedToEveryone(t *testing.T) {
	t.Parallel()

	guest := serve(t, func(*settings) {})

	for name, client := range map[string]*laraveltest.Client{"a guest": guest, "an administrator": signedIn(t, guest, true)} {
		for _, path := range []string{"/admin", "/admin/posts/1"} {
			res := client.Get(path)
			if res.Status != http.StatusForbidden {
				t.Errorf("%s at %s: got %d, want 403", name, path, res.Status)
			}
			res.AssertSee("You don't have access to this panel.").AssertSee("Config.CanAccess").AssertDontSee(`id="wheelhouse"`)
			secured(t, res)
		}
	}

	production := serve(t, func(*settings) {}, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	production.Get("/admin").AssertForbidden().AssertDontSee("CanAccess")
}

func TestAGuestIsAskedToSignIn(t *testing.T) {
	t.Parallel()

	client := serve(t, open)

	res := client.Get("/admin")
	res.AssertUnauthorized().AssertSee("Sign in to the application to open this panel.")
	secured(t, res)

	api := client.GetJSON("/admin/api/nope")
	api.AssertUnauthorized().AssertJSONPath("message", "Unauthenticated.")
	secured(t, api)
}

func TestCanAccessDecidesWhoOpensThePanel(t *testing.T) {
	t.Parallel()

	client := serve(t, func(cfg *settings) {
		open(cfg)
		cfg.Brand.Name = `Acme "Admin" <3`
	})

	member := signedIn(t, client, false).Get("/admin")
	member.AssertForbidden().AssertSee("You don't have access to this panel.")
	secured(t, member)

	admin := signedIn(t, client, true)
	for _, path := range []string{"/admin", "/admin/", "/admin/anything/here"} {
		res := admin.Get(path)
		res.AssertOK()
		secured(t, res)

		found := regexp.MustCompile(`<div id="wheelhouse" data-config="([^"]*)"`).FindStringSubmatch(res.Body)
		if found == nil {
			t.Fatalf("%s: no root element in %s", path, res.Body)
		}
		var page map[string]string
		if err := json.Unmarshal([]byte(html.UnescapeString(found[1])), &page); err != nil {
			t.Fatal(err)
		}
		if page["path"] != "/admin" || page["apiBase"] != "/admin/api/v1" || page["brand"] != `Acme "Admin" <3` || len(page) != 3 {
			t.Errorf("%s: got config %v", path, page)
		}
	}
}

func TestAPanelHiddenAsNotFoundStaysHidden(t *testing.T) {
	t.Parallel()

	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return auth.DenyAsNotFound() }
	})
	member := signedIn(t, client, false)

	for _, path := range []string{"/admin", "/admin/api/nope"} {
		res := member.Get(path)
		res.AssertNotFound().AssertDontSee("access to this panel").AssertDontSee(`id="wheelhouse"`)
		secured(t, res)
	}
}

func TestADeniedUserIsRefusedByTheAPIToo(t *testing.T) {
	t.Parallel()

	client := serve(t, open)

	res := signedIn(t, client, false).GetJSON("/admin/api/v1/nope")

	res.AssertForbidden().AssertJSONPath("message", "This action is unauthorized.")
	secured(t, res)
}

func TestTheShellLoadsItsAssets(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	res := signedIn(t, client, true).Get("/admin")
	res.AssertOK().
		AssertSeeHTML(`<meta name="csrf-token"`).
		AssertSee("<noscript>").
		AssertSee(`<meta property="csp-nonce"`)

	urls := regexp.MustCompile(`(?:src|href)="(/admin/assets/[^"]+)"`).FindAllStringSubmatch(res.Body, -1)
	if len(urls) < 2 {
		t.Fatalf("got asset links %v", urls)
	}
	for _, url := range urls {
		if strings.Contains(url[1], "?") {
			t.Errorf("%s has a query string", url[1])
		}
		client.Get(url[1]).AssertOK().
			AssertHeader("Cache-Control", "public, max-age=31536000, immutable").
			AssertHeaderMissing("Set-Cookie")
	}
}

func TestAnAbilityThatFailsIsAServerError(t *testing.T) {
	t.Parallel()

	down := errors.New("db down")
	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return down }
	}, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))

	res := signedIn(t, client, true).Get("/admin")

	res.AssertInternalServerError().AssertReported(down).AssertDontSee("db down").AssertDontSee(`id="wheelhouse"`)
	secured(t, res)
}

func TestEveryResponseHasItsOwnNonce(t *testing.T) {
	t.Parallel()

	client := signedIn(t, serve(t, open), true)

	if first, second := secured(t, client.Get("/admin")), secured(t, client.Get("/admin")); first == second {
		t.Fatalf("both responses carry %q", first)
	}
}

func TestUnknownAPIPathsAnswerJSON404(t *testing.T) {
	t.Parallel()

	client := signedIn(t, serve(t, open), true).WithHeader("Sec-Fetch-Site", "same-origin")

	for name, res := range map[string]*webtest.Response{
		"GET v1":  client.Get("/admin/api/v1/nope"),
		"GET api": client.Get("/admin/api/nope"),
		"the api": client.Get("/admin/api"),
		"POST":    client.PostJSON("/admin/api/v1/nope", map[string]any{}),
		"DELETE":  client.DeleteJSON("/admin/api/v1/nope"),
	} {
		if res.Status != http.StatusNotFound || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
			t.Errorf("%s: got %d %q: %s", name, res.Status, res.Header.Get("Content-Type"), res.Body)
		}
		secured(t, res)
	}
}

func TestAWriteFromAnotherSiteIsRefused(t *testing.T) {
	t.Parallel()

	client := signedIn(t, serve(t, open), true).WithHeader("Sec-Fetch-Site", "cross-site")

	client.PostJSON("/admin/api/v1/nope", map[string]any{}).
		AssertForbidden().
		AssertHeader("X-CSRF-Error", "token-mismatch")
}

func reportedMentions(words ...string) func(error) bool {
	return func(err error) bool {
		for _, word := range words {
			if !strings.Contains(err.Error(), word) {
				return false
			}
		}

		return true
	}
}

func TestAPanelWithoutItsMiddlewareServesNothing(t *testing.T) {
	t.Parallel()

	for name, removed := range map[string]web.Middleware{
		"middleware.ValidateCSRFToken": middleware.ValidateCSRFToken{},
		"middleware.EncryptCookies":    middleware.EncryptCookies{},
	} {
		client := serve(t, open, withHostRoute, withMiddleware(func(m *laravel.Middleware) { m.Remove(removed) }))

		for _, path := range []string{"/admin", "/admin/x", "/admin/api/nope"} {
			res := client.Get(path)
			res.AssertInternalServerError().AssertReportedWhere(reportedMentions(name, "bootstrap/app.go"))
			secured(t, res)
		}
		client.Get("/host").AssertOK()
	}

	// Without a session, the framework's own CSRF middleware fails every web
	// request before a route's middleware runs, so the panel stays closed.
	client := serve(t, open, withMiddleware(func(m *laravel.Middleware) { m.Remove(middleware.StartSession{}) }))
	client.Get("/admin").AssertInternalServerError().AssertReportedWhere(reportedMentions("StartSession"))
}

func TestExcludingThePanelFromCSRFStopsItsWrites(t *testing.T) {
	t.Parallel()

	for name, replacement := range map[string]web.Middleware{
		"by value":   middleware.ValidateCSRFToken{Except: []string{"admin/*"}},
		"by pointer": &middleware.ValidateCSRFToken{Except: []string{"admin/*"}},
	} {
		client := signedIn(t, serve(t, open, withMiddleware(func(m *laravel.Middleware) {
			m.Web.Remove(middleware.ValidateCSRFToken{})
			m.Web.Append(replacement)
		})), true)

		res := client.WithHeader("Sec-Fetch-Site", "cross-site").PostJSON("/admin/api/v1/nope", map[string]any{})
		if res.Status != http.StatusInternalServerError {
			t.Errorf("%s: got %d, want 500", name, res.Status)
		}
		res.AssertReportedWhere(reportedMentions("Except", "admin/*", "bootstrap/app.go"))
		secured(t, res)

		client.Get("/admin").AssertOK()
	}
}

func TestAnApplicationsOwnSessionGuardIsUsed(t *testing.T) {
	t.Parallel()

	client := serve(t, open, withMiddleware(func(m *laravel.Middleware) {
		m.Web.Append(auth.Session[testapp.User]{})
	}))

	signedIn(t, client, true).Get("/admin").AssertOK()
}

// customer is a second user type of an application.
type customer struct{ testapp.User }

// The session holds a user's ID and no type, so a guard for another type would
// hand its user to the panel as whoever has that ID.
func TestAPanelCantShareTheSessionWithAnotherUserType(t *testing.T) {
	t.Parallel()

	for name, guard := range map[string]web.Middleware{"by value": auth.Session[customer]{}, "by pointer": &auth.Session[customer]{}} {
		client := serve(t, open, withMiddleware(func(m *laravel.Middleware) { m.Web.Append(guard) }))

		for _, path := range []string{"/admin", "/admin/api/v1/meta"} {
			res := client.Get(path)
			if res.Status != http.StatusInternalServerError {
				t.Errorf("%s, %s: got %d, want 500", name, path, res.Status)
			}
			res.AssertReportedWhere(reportedMentions("auth.Session", "customer", "testapp.User", "bootstrap/app.go"))
			secured(t, res)
		}
	}
}

// Signing in through the framework, not ActingAs, so that the panel loads the
// user from the session.
func TestAUserTheApplicationSignedInOpensThePanel(t *testing.T) {
	t.Parallel()

	login := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Middleware(auth.Session[testapp.User]{}).Get("/sign-in", func(r *web.Request) *web.Response {
				user, err := model.Query[testapp.User]().Where("email", "=", "ana@example.com").First(r)
				if err == nil {
					err = auth.Login(r, &user, false)
				}
				if err != nil {
					return web.Fail(err)
				}

				return web.Text("signed in")
			})
		}
	})

	for name, admin := range map[string]bool{"an administrator": true, "a member": false} {
		client := serve(t, open, login)
		user := testapp.User{Name: "Ana", Email: "ana@example.com", IsAdmin: admin}
		if err := model.Create(client.Context(), &user); err != nil {
			t.Fatal(err)
		}

		client.Get("/admin").AssertUnauthorized()
		client.Get("/sign-in").AssertOK()

		want := http.StatusForbidden
		if admin {
			want = http.StatusOK
		}
		if res := client.Get("/admin"); res.Status != want {
			t.Errorf("%s: got %d, want %d", name, res.Status, want)
		}
	}
}

func TestARouteTheApplicationAlreadyHasStopsStartup(t *testing.T) {
	t.Parallel()

	options := testapp.Options(wheelhouse.New(open))
	options.Config, options.Env = laraveltest.Config(), config.NewEnv(nil)
	options.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Get("/admin", func(*web.Request) *web.Response { return web.Text("mine") })
	}

	if _, err := laravel.New(options); err == nil || !strings.Contains(err.Error(), "/admin") {
		t.Fatalf("got %v, want a route conflict", err)
	}
}

func TestThePanelMoves(t *testing.T) {
	t.Parallel()

	client := serve(t, open, laraveltest.Env(map[string]string{"WHEELHOUSE_PATH": "/back-office"}))
	admin := signedIn(t, client, true)

	res := admin.Get("/back-office/posts")
	res.AssertOK().AssertSee("/back-office/assets/").AssertSee("/back-office/api/v1").AssertDontSee("/admin")
	secured(t, res)
	admin.Get("/back-office/api/nope").AssertNotFound()
	admin.Get("/admin").AssertNotFound()
}

// Spike S4: the ability that guards the panel also answers outside a request,
// as a queued job asks it.
func TestTheAbilityAnswersOutsideARequest(t *testing.T) {
	t.Parallel()

	ctx := serve(t, open).Context()

	for _, admin := range []bool{true, false} {
		user := testapp.User{Name: "Ana", IsAdmin: admin}
		allowed, err := auth.Can(auth.WithUser(ctx, &user), auth.Ability[testapp.User](adminsOnly))
		if err != nil || allowed != admin {
			t.Errorf("admin %v: got %v, %v", admin, allowed, err)
		}
	}
}
