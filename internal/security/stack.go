package security

import (
	"fmt"
	"reflect"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
)

// Find returns the first middleware of type T in stack, whether the stack
// holds it by value or by pointer.
func Find[T web.Middleware](stack web.Stack) (T, bool) {
	for _, m := range stack {
		if value, ok := m.(T); ok {
			return value, true
		}
		if pointer, ok := any(m).(*T); ok && pointer != nil {
			return *pointer, true
		}
	}

	var none T

	return none, false
}

// CheckSessions records every session guard in stack that signs in a user type
// other than U. The session holds a user's ID and no type, so a user of one
// type would open as whoever of the other has that ID.
func CheckSessions[U auth.Authenticatable](stack web.Stack, found *problems.List) {
	ours := reflect.TypeFor[auth.Session[U]]()
	for _, m := range stack {
		guard := reflect.TypeOf(m)
		if guard.Kind() == reflect.Pointer {
			guard = guard.Elem()
		}
		// Go can't match a generic type whatever its argument, so by name.
		if guard == ours || guard.PkgPath() != ours.PkgPath() || !strings.HasPrefix(guard.Name(), "Session[") {
			continue
		}
		found.Add("bootstrap/app.go",
			fmt.Sprintf("the web middleware group has %s, and the panel signs in %s. A session holds only a user's ID, so a user of one type would open as the other.", guard, reflect.TypeFor[U]()),
			"Sign in one user type by session, and give that type to wheelhouse.New.")
	}
}

// CheckStack records every middleware the panel needs that the web group
// doesn't have.
func CheckStack(stack web.Stack, found *problems.List) {
	require[middleware.EncryptCookies](stack, found)
	require[middleware.StartSession](stack, found)
	require[middleware.ValidateCSRFToken](stack, found)
}

func require[T web.Middleware](stack web.Stack, found *problems.List) {
	if _, ok := Find[T](stack); ok {
		return
	}

	var missing T
	found.Add("bootstrap/app.go",
		fmt.Sprintf("the web middleware group has no %T.", missing),
		"Don't remove it in the Middleware option: the panel needs it.")
}
