package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"app/tests"
)

func TestSigningInOpensThePanel(t *testing.T) {
	t.Parallel()

	admin := tests.SignIn(t, "admin@example.com")
	admin.Get("/admin").AssertOK()

	member := tests.New(t, nil).WithHeader("Sec-Fetch-Site", "same-origin")
	member.Post("/admin/login", url.Values{"login": {"member@example.com"}, "password": {"password"}}).
		AssertGuest().AssertSee("You don&#39;t have access to this panel.")
}

func TestTheKnownPasswordIsOnlyForDevelopment(t *testing.T) {
	t.Parallel()

	client := tests.New(t, map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com"}).
		WithHeader("Sec-Fetch-Site", "same-origin")

	client.Post("/admin/login", url.Values{"login": {"admin@example.com"}, "password": {"password"}}).
		AssertGuest().AssertSee("These credentials do not match our records.")
}

// Not parallel: the application reads the setting from the process.
func TestThePasswordlessLoginIsOffByDefault(t *testing.T) {
	for name, test := range map[string]struct {
		env, setting string
		want         int
	}{
		"in development":          {"local", "", http.StatusNotFound},
		"asked for in production": {"production", "true", http.StatusNotFound},
		"asked for by the tests":  {"local", "true", http.StatusNoContent},
	} {
		t.Setenv("BASIC_TEST_LOGIN", test.setting)
		client := tests.New(t, map[string]string{"APP_ENV": test.env, "APP_URL": "http://example.com"}).
			WithHeader("Sec-Fetch-Site", "same-origin")

		if res := client.Post("/dev/login/admin@example.com", nil); res.Status != test.want {
			t.Errorf("%s: got %d, want %d", name, res.Status, test.want)
		}
	}
}
