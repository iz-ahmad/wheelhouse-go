package wheelhouse_test

import (
	"encoding/json"
	"html"
	"maps"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
)

var (
	htmlTag    = regexp.MustCompile(`<html[^>]*>`)
	dataConfig = regexp.MustCompile(`data-config="([^"]*)"`)
	fontLink   = regexp.MustCompile(`<link rel="preload" href="(/admin/assets/inter-latin-wght-normal-[^"]+\.woff2)" as="font" type="font/woff2" crossorigin>`)
	styleTag   = regexp.MustCompile(`(?s)<style nonce="([^"]+)">(.*?)</style>`)
)

type settingsOnPage struct {
	Path     string            `json:"path"`
	APIBase  string            `json:"apiBase"`
	Brand    string            `json:"brand"`
	Logo     string            `json:"logo"`
	DarkLogo string            `json:"darkLogo"`
	Locale   string            `json:"locale"`
	Messages map[string]string `json:"messages"`
	SignIn   string            `json:"signIn"`
	SignOut  string            `json:"signOut"`
	// NoticeFor is in milliseconds, and 0 keeps a notice open.
	NoticeFor int64 `json:"noticeFor"`
}

func onPage(t *testing.T, body string) settingsOnPage {
	t.Helper()

	found := dataConfig.FindStringSubmatch(body)
	if found == nil {
		t.Fatalf("no data-config: %s", body)
	}
	var out settingsOnPage
	if err := json.Unmarshal([]byte(html.UnescapeString(found[1])), &out); err != nil {
		t.Fatal(err)
	}

	return out
}

func TestThePageKnowsThemeAndDirection(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		locale, cookie, want string
	}{
		"by default":            {"en", "", `<html lang="en" dir="ltr">`},
		"dark":                  {"en", "dark.open", `<html lang="en" dir="ltr" data-theme="dark">`},
		"light":                 {"en", "light.collapsed", `<html lang="en" dir="ltr" data-theme="light">`},
		"Arabic":                {"ar", "", `<html lang="ar" dir="rtl">`},
		"a regional variant":    {"ar_EG", "", `<html lang="ar-EG" dir="rtl">`},
		"Persian":               {"fa", "system.open", `<html lang="fa" dir="rtl">`},
		"a nonsense preference": {"en", "blue.open", `<html lang="en" dir="ltr">`},
	} {
		client := signedIn(t, serve(t, open, laraveltest.Env(map[string]string{"APP_LOCALE": test.locale})), true)
		if test.cookie != "" {
			client = client.WithCookie("wheelhouse_preferences", test.cookie)
		}

		res := client.Get("/admin")
		res.AssertOK()

		if got := htmlTag.FindString(res.Body); got != test.want {
			t.Errorf("%s: got %s, want %s", name, got, test.want)
		}
	}
}

func TestTheNoticePageHasADirection(t *testing.T) {
	t.Parallel()

	res := serve(t, open, laraveltest.Env(map[string]string{"APP_LOCALE": "he"})).Get("/admin")

	if got := htmlTag.FindString(res.Body); got != `<html lang="he" dir="rtl">` {
		t.Errorf("got %s", got)
	}
}

func TestThePageCarriesTheBrand(t *testing.T) {
	t.Parallel()

	client := signedIn(t, serve(t, func(cfg *settings) {
		open(cfg)
		cfg.Brand.Accent = "#ffff00"
		cfg.Brand.Logo = "/images/logo.svg"
		cfg.Brand.DarkLogo = "/images/logo-dark.svg"
		cfg.Brand.Favicon = "/images/favicon.png"
	}), true)

	res := client.Get("/admin")
	res.AssertOK()

	if got := onPage(t, res.Body); got.Logo != "/images/logo.svg" || got.DarkLogo != "/images/logo-dark.svg" || got.Locale != "en" || len(got.Messages) != 0 {
		t.Errorf("got %+v", got)
	}
	if !strings.Contains(res.Body, `<link rel="icon" href="/images/favicon.png">`) {
		t.Errorf("no favicon: %s", res.Body)
	}
	style := styleTag.FindStringSubmatch(res.Body)
	if style == nil || !strings.Contains(res.Header.Get("Content-Security-Policy"), "'nonce-"+style[1]+"'") {
		t.Fatalf("no style under the policy's nonce: %s", res.Body)
	}
	for _, want := range []string{"--wh-accent:#", "--wh-on-accent:#", `:root[data-theme="dark"]`, "prefers-color-scheme: dark"} {
		if !strings.Contains(style[2], want) {
			t.Errorf("the style lacks %q: %s", want, style[2])
		}
	}
	// Yellow reads on the dark page and not on the light one.
	if !strings.Contains(style[2], `--wh-accent:#ffff00`) || strings.HasPrefix(style[2], ":root{--wh-accent:#ffff00") || strings.Contains(style[2], "ZgotmplZ") {
		t.Errorf("got %s", style[2])
	}
}

func TestEveryPagePreloadsTheTextFont(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	guest := client.NewBrowser().Get("/admin/login")
	member := signedIn(t, client, true).Get("/admin")

	for name, res := range map[string]*webtest.Response{"sign-in": guest, "shell": member} {
		res.AssertOK()
		found := fontLink.FindStringSubmatch(res.Body)
		if found == nil {
			t.Fatalf("%s: no preloaded font: %s", name, res.Body)
		}
		client.Get(found[1]).AssertOK().AssertHeader("Content-Type", "font/woff2")
	}
}

func TestTheDefaultAccentIsIndigo(t *testing.T) {
	t.Parallel()

	res := signedIn(t, serve(t, open), true).Get("/admin")

	style := styleTag.FindStringSubmatch(res.Body)
	if style == nil || !strings.HasPrefix(style[2], ":root{--wh-accent:#4f46e5;--wh-on-accent:#ffffff;--wh-mark:#4f46e5}") {
		t.Fatalf("got %v", style)
	}
	if got := strings.Count(style[2], "--wh-mark:#7771eb"); got != 2 {
		t.Errorf("the dark mark is set %d times, want 2: %s", got, style[2])
	}
}

func TestInterfaceTextIsTranslated(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"es.json": {Data: []byte(`{"Retry":"Reintentar","Elsewhere":"x"}`)}}
	})
	client := signedIn(t, serve(t, open, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "es"})), true)

	res := client.Get("/admin")

	if got := onPage(t, res.Body).Messages; !maps.Equal(got, map[string]string{"retry": "Reintentar"}) {
		t.Errorf("got %v", got)
	}
}

func TestTheTextAroundTheInterfaceIsTranslated(t *testing.T) {
	t.Parallel()

	translations := laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"es.json": {Data: []byte(`{
			"You don't have access to this panel.":"No tienes acceso a este panel.",
			"Loading… If this stays, reload the page.":"Cargando…",
			"Turn on JavaScript to use this panel.":"Activa JavaScript."}`)}}
	})
	client := serve(t, open, translations, laraveltest.Env(map[string]string{"APP_LOCALE": "es"}))

	signedIn(t, client, false).Get("/admin").AssertForbidden().AssertSee("No tienes acceso a este panel.")

	signedIn(t, client, true).Get("/admin").AssertOK().AssertSee("Cargando…").AssertSee("Activa JavaScript.")
}

func TestThePageSaysHowLongANoticeStays(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		set  wheelhouse.Notices
		want int64
	}{
		"by default":             {wheelhouse.Notices{}, 4000},
		"a time of its own":      {wheelhouse.Notices{Duration: 8 * time.Second}, 8000},
		"kept open":              {wheelhouse.Notices{KeepOpen: true}, 0},
		"kept open, with a time": {wheelhouse.Notices{Duration: 2 * time.Second, KeepOpen: true}, 0},
	} {
		client := signedIn(t, serve(t, func(cfg *settings) {
			open(cfg)
			cfg.Notices = test.set
		}), true)

		res := client.Get("/admin")
		res.AssertOK()

		if got := onPage(t, res.Body).NoticeFor; got != test.want {
			t.Errorf("%s: got %d, want %d", name, got, test.want)
		}
	}
}
