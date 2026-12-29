package wheelhouse_test

import (
	"context"
	"errors"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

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
	_ = []laravel.UserProvider{laravel.Users[suspendable](suspendedOut{})}
}

func challengeForm(r *web.Request) *web.Response {
	user, err := auth.ChallengedUser[enrolled](r)
	switch {
	case err != nil:
		return web.Fail(err)
	case user == nil:
		return web.RedirectRoute("wheelhouse.login")
	}

	// Your own page, with a field named "code".
	return web.Text("a code for " + user.Email)
}

func challenge(r *web.Request) *web.Response {
	err := auth.CompleteTwoFactorChallenge(r, r.PostFormValue("code"))
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		return web.RedirectRoute("wheelhouse.login")
	case err != nil:
		return web.Fail(err)
	}

	return auth.RedirectIntended("/")
}

// suspendable is the guide's models.User, with its suspended_at column and
// the deleted_at that gives users a trash.
type suspendable struct {
	model.Model
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	SuspendedAt   *time.Time
	DeletedAt     *time.Time
}

func (suspendable) TableName() string        { return "users" }
func (u suspendable) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u suspendable) AuthPassword() string   { return u.Password }

func (u suspendable) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

type trashedOut struct{ auth.ModelUsers[suspendable] }

func (trashedOut) Find(ctx context.Context, id string) (*suspendable, error) {
	user, err := model.Query[suspendable]().WhereNull("deleted_at").Find(ctx, id)

	return &user, err
}

func (trashedOut) FindForLogin(ctx context.Context, email string) (*suspendable, error) {
	user, err := model.Query[suspendable]().WhereNull("deleted_at").WhereEq("email", email).First(ctx)

	return &user, err
}

func (u trashedOut) FindByEmail(ctx context.Context, email string) (*suspendable, error) {
	return u.FindForLogin(ctx, email)
}

type suspendedOut struct{ auth.ModelUsers[suspendable] }

func (suspendedOut) Find(ctx context.Context, id string) (*suspendable, error) {
	user, err := model.Query[suspendable]().WhereNull("suspended_at").Find(ctx, id)

	return &user, err
}

func (suspendedOut) FindForLogin(ctx context.Context, email string) (*suspendable, error) {
	user, err := model.Query[suspendable]().WhereNull("suspended_at").WhereEq("email", email).First(ctx)

	return &user, err
}

func (u suspendedOut) FindByEmail(ctx context.Context, email string) (*suspendable, error) {
	return u.FindForLogin(ctx, email)
}
