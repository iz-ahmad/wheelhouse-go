package feature_test

import (
	"net/http"
	"testing"

	"app/tests"
)

func TestTheDevelopmentLoginOpensThePanel(t *testing.T) {
	t.Parallel()

	for email, want := range map[string]int{"admin@example.com": http.StatusOK, "member@example.com": http.StatusForbidden} {
		client := tests.New(t, map[string]string{"APP_ENV": "local"}).WithHeader("Sec-Fetch-Site", "same-origin")

		client.Get("/admin").AssertUnauthorized()
		client.Post("/dev/login/"+email, nil).AssertStatus(http.StatusNoContent)

		client.Get("/admin").AssertStatus(want)
	}
}

func TestTheDevelopmentLoginExistsOnlyInDevelopment(t *testing.T) {
	t.Parallel()

	client := tests.New(t, map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com"}).WithHeader("Sec-Fetch-Site", "same-origin")

	client.Post("/dev/login/admin@example.com", nil).AssertNotFound()
	client.Get("/admin").AssertUnauthorized()
}
