package security_test

import (
	"testing"

	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/security"
)

func TestThePolicy(t *testing.T) {
	t.Parallel()

	want := "default-src 'none'; script-src 'nonce-abc' 'strict-dynamic'; style-src 'self' 'nonce-abc'; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; form-action 'self'; " +
		"base-uri 'none'; frame-ancestors 'none'; object-src 'none'"
	if got := security.Policy("abc"); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestFindMatchesAValueAndAPointer(t *testing.T) {
	t.Parallel()

	for name, stack := range map[string]web.Stack{
		"value":   {middleware.ValidateCSRFToken{Except: []string{"a/*"}}},
		"pointer": {&middleware.ValidateCSRFToken{Except: []string{"a/*"}}},
	} {
		found, ok := security.Find[middleware.ValidateCSRFToken](stack)
		if !ok || len(found.Except) != 1 {
			t.Errorf("%s: got %+v, %v", name, found, ok)
		}
	}

	if _, ok := security.Find[middleware.StartSession](web.Stack{middleware.EncryptCookies{}}); ok {
		t.Error("found a middleware that isn't there")
	}
}

func TestCheckStackNamesEveryMissingMiddleware(t *testing.T) {
	t.Parallel()

	var found problems.List
	security.CheckStack(web.Stack{middleware.StartSession{}}, &found)

	want := "wheelhouse: 2 problems stop the panel from starting:\n" +
		"  - bootstrap/app.go: the web middleware group has no middleware.EncryptCookies. Don't remove it in the Middleware option: the panel needs it.\n" +
		"  - bootstrap/app.go: the web middleware group has no middleware.ValidateCSRFToken. Don't remove it in the Middleware option: the panel needs it."
	if err := found.Err(); err == nil || err.Error() != want {
		t.Fatalf("got %v", err)
	}

	var none problems.List
	security.CheckStack(web.Stack{middleware.EncryptCookies{}, &middleware.StartSession{}, middleware.ValidateCSRFToken{}}, &none)
	if err := none.Err(); err != nil {
		t.Fatal(err)
	}
}
