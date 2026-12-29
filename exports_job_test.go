package wheelhouse_test

import (
	"context"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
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
