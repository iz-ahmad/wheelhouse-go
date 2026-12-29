package wheelhouse_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type stock struct{ resource.Base[testapp.Product] }

func TestAQueuedExportRefusesAUserInTheTrash(t *testing.T) {
	t.Parallel()

	panel := wheelhouse.New(func(cfg *wheelhouse.Config[suspendable]) {
		cfg.CanAccess = func(context.Context, *suspendable) error { return nil }
		cfg.Resources = []resource.Resource{stock{}}
		cfg.AllowAll = true
		cfg.Exports.Queue = true
	})
	client := laraveltest.New(t, testapp.Options(panel),
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase, laraveltest.FakeDisk())
	ctx := client.Context()
	user := suspendable{Name: "Ana", Email: "ana@example.com"}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}
	queued := queuetest.New(client)
	runner := laravel.ServicesOf[*exports.Runner](ctx)
	e, err := runner.Start(auth.WithUser(ctx, &user), user.AuthIdentifier(), wheelhouse.ScreenOf(panel, "products"), screens.Export{Format: sheet.CSV})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("users").WhereEq("id", user.ID).Update(ctx, db.Values{"deleted_at": date.Now(ctx)}); err != nil {
		t.Fatal(err)
	}

	client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

	got, err := saved.AnyExport(ctx, e.ID)
	if err != nil || got.State != saved.Failed || got.Problem != "You may no longer export this." {
		t.Errorf("got %+v, %v", got, err)
	}
}

type requestKey struct{}

type productScope = func(context.Context, *model.Builder[testapp.Product]) *model.Builder[testapp.Product]

// carried is a resource whose Scope or tab reads what the request carries,
// which a job doesn't have.
type carried struct {
	resource.Base[testapp.Product]
	scope, mine productScope
}

func (c carried) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{ViewAny: everyone, Export: everyone, Scope: c.scope, AllRecords: c.scope == nil}
}

func (c carried) Tabs() []tab.Tab {
	if c.mine == nil {
		return nil
	}

	return []tab.Tab{tab.Where("mine", c.mine)}
}

func TestAQueuedExportNeverHoldsMoreThanTheRequestSaw(t *testing.T) {
	t.Parallel()

	whenCarried := func(ctx context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		if name, ok := ctx.Value(requestKey{}).(string); ok {
			q = q.WhereEq("name", name)
		}

		return q
	}
	for name, test := range map[string]struct {
		resource carried
		refused  bool
	}{
		"a scope that loses a condition": {carried{scope: whenCarried}, true},
		"a tab that loses a condition":   {carried{mine: whenCarried}, true},
		"a scope that binds another value": {carried{
			scope: func(ctx context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
				name, _ := ctx.Value(requestKey{}).(string)

				return q.WhereEq("name", name)
			},
		}, true},
		// The time differs by the time the job runs, which is no difference.
		"a scope that reads the time": {carried{
			scope: func(ctx context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
				return q.Where("created_at", "<", date.Now(ctx).Add(time.Hour))
			},
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := serve(t, func(cfg *settings) {
				cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
				cfg.Resources = []resource.Resource{test.resource}
				cfg.Exports = wheelhouse.Exports{Direct: 1, Queue: true}
			}, laraveltest.FakeDisk())
			user := testapp.User{Name: "Ana", Email: "ana@example.com"}
			seed(t, client, &user)
			seed(t, client, goods("chair"), goods("chair"), goods("desk"))
			queued := queuetest.New(client)
			plain := client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
			request := plain.WithContext(func(ctx context.Context) context.Context {
				return context.WithValue(ctx, requestKey{}, "chair")
			})

			res := request.PostJSON(exportPath, map[string]any{"format": "csv"})
			if res.Status != http.StatusAccepted {
				t.Fatalf("got %d: %s", res.Status, res.Body)
			}
			e := decode[api.Export](t, res)

			client.TravelTo(date.Now(client.Context()).Add(time.Minute))
			client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

			got, err := saved.AnyExport(client.Context(), e.ID)
			if err != nil {
				t.Fatal(err)
			}
			want, problem := saved.Ready, ""
			if test.refused {
				want, problem = saved.Failed, "This list can't be prepared in the background. Narrow it and export again."
			}
			if got.State != want || got.Problem != problem {
				t.Errorf("got state %q, %q", got.State, got.Problem)
			}
			if kept := client.Context(); test.refused {
				if found, err := storage.From(kept).Exists(kept, got.Path); err != nil || found {
					t.Errorf("a file was written: %v, %v", found, err)
				}
			}
		})
	}
}

// numbered is a user known by a number that isn't its row's key.
type numbered struct {
	model.Model
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
}

func (numbered) TableName() string           { return "users" }
func (u numbered) AuthIdentifier() string    { return strconv.FormatInt(u.ID+1, 10) }
func (u numbered) AuthPassword() string      { return u.Password }
func (u numbered) AuthRememberToken() string { return "" }

// The number of one user is the key of another's row.
func TestAQueuedExportNeverRunsAsSomeoneElse(t *testing.T) {
	t.Parallel()

	panel := wheelhouse.New(func(cfg *wheelhouse.Config[numbered]) {
		cfg.CanAccess = func(context.Context, *numbered) error { return nil }
		cfg.Resources = []resource.Resource{stock{}}
		cfg.AllowAll = true
		cfg.Exports.Queue = true
	})
	client := laraveltest.New(t, testapp.Options(panel),
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase, laraveltest.FakeDisk())
	ctx := client.Context()
	ana := numbered{Name: "Ana", Email: "ana@example.com"}
	bo := numbered{Name: "Bo", Email: "bo@example.com"}
	for _, user := range []*numbered{&ana, &bo} {
		if err := model.Create(ctx, user); err != nil {
			t.Fatal(err)
		}
	}
	queued := queuetest.New(client)
	runner := laravel.ServicesOf[*exports.Runner](ctx)
	e, err := runner.Start(auth.WithUser(ctx, &ana), ana.AuthIdentifier(), wheelhouse.ScreenOf(panel, "products"), screens.Export{Format: sheet.CSV})
	if err != nil {
		t.Fatal(err)
	}

	client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

	got, err := saved.AnyExport(ctx, e.ID)
	if err != nil || got.State != saved.Failed || got.Problem != "You may no longer export this." {
		t.Errorf("got %+v, %v", got, err)
	}
}
