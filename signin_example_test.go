package wheelhouse_test

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// The code of docs/sign-in.md, so that it compiles.

func Example_signIn() {
	wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(_ context.Context, user *testapp.User) error {
			return auth.Allow(user.IsAdmin)
		}
		cfg.Grant = func(user *testapp.User) { user.IsAdmin = true }
		cfg.OwnSignIn = true
	})
	_ = func(m *laravel.Middleware) {
		m.Web.Append(auth.Session[testapp.User]{Username: "name"})
		m.Web.Append(auth.Session[testapp.User]{RememberFor: 30 * 24 * time.Hour})
	}
	_ = []laravel.UserProvider{laravel.Users[testapp.User](suspendedOut{})}
}

type suspendedOut struct{ auth.ModelUsers[testapp.User] }

func (suspendedOut) Find(ctx context.Context, id string) (*testapp.User, error) {
	user, err := model.Query[testapp.User]().WhereNull("suspended_at").Find(ctx, id)

	return auth.Found(&user, err)
}

func (suspendedOut) FindForLogin(ctx context.Context, email string) (*testapp.User, error) {
	user, err := model.Query[testapp.User]().WhereNull("suspended_at").WhereEq("email", email).First(ctx)

	return auth.Found(&user, err)
}
