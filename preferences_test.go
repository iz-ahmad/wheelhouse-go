package wheelhouse_test

import (
	"net/http"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
)

const preferences = "/admin/api/v1/preferences"

func TestPreferences(t *testing.T) {
	t.Parallel()

	client := store(t)

	res := client.PutJSON(preferences, map[string]string{"theme": "dark", "sidebar": "collapsed"})
	res.AssertStatus(http.StatusNoContent)

	var set *http.Cookie
	for _, cookie := range (&http.Response{Header: res.Header}).Cookies() {
		if cookie.Name == "wheelhouse_preferences" {
			set = cookie
		}
	}
	if set == nil || !set.HttpOnly || set.Path != "/admin" || set.MaxAge != 365*24*60*60 || set.SameSite != http.SameSiteLaxMode {
		t.Fatalf("got cookie %+v", set)
	}

	if got := get[api.Meta](t, client, "/meta").Preferences; got != (api.Preferences{Theme: "dark", Sidebar: "collapsed"}) {
		t.Errorf("got %+v", got)
	}
}

func TestBadPreferencesAreRefused(t *testing.T) {
	t.Parallel()

	client := store(t)

	for name, body := range map[string]map[string]string{
		"an unknown theme":   {"theme": "blue", "sidebar": "open"},
		"an unknown sidebar": {"theme": "dark", "sidebar": "gone"},
		"nothing":            {},
	} {
		res := client.PutJSON(preferences, body)
		res.AssertStatus(http.StatusUnprocessableEntity)
		if len(res.Header.Values("Set-Cookie")) > 0 && get[api.Meta](t, client, "/meta").Preferences.Theme != "system" {
			t.Errorf("%s: was saved", name)
		}
	}
}

func TestACookieThatIsNotOursMeansTheDefaults(t *testing.T) {
	t.Parallel()

	defaults := api.Preferences{Theme: "system", Sidebar: "open"}

	// The test client encrypts WithCookie's value, as the panel would have.
	plain := store(t).WithHeader("Cookie", "wheelhouse_preferences=dark.collapsed")
	if got := get[api.Meta](t, plain, "/meta").Preferences; got != defaults {
		t.Errorf("an unencrypted cookie: got %+v", got)
	}

	nonsense := store(t).WithCookie("wheelhouse_preferences", "blue.gone")
	if got := get[api.Meta](t, nonsense, "/meta").Preferences; got != defaults {
		t.Errorf("unknown values: got %+v", got)
	}
}

func TestAnotherSiteCantChangePreferences(t *testing.T) {
	t.Parallel()

	client := store(t).WithHeader("Sec-Fetch-Site", "cross-site")

	client.PutJSON(preferences, map[string]string{"theme": "dark", "sidebar": "open"}).AssertForbidden()
}
