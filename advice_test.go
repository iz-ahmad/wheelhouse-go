package wheelhouse_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// tagged is a panel over more tags than fit a small table, with the queries it
// runs counted.
func tagged(t *testing.T, debug string) (*laraveltest.Client, *atomic.Int64) {
	t.Helper()

	var queries atomic.Int64
	options := testapp.Options(wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{resource.Of[testapp.Tag]()}
	}))
	options.QueryListener = func(context.Context, db.ExecutedQuery) { queries.Add(1) }
	client := laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL(), "APP_DEBUG": debug}), laraveltest.RefreshDatabase)
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	seed(t, client, &user)
	rows := make([]db.Values, 1000)
	for i := range rows {
		rows[i] = db.Values{"name": "n"}
	}
	for range 11 {
		if err := db.Table("tags").Insert(client.Context(), rows...); err != nil {
			t.Fatal(err)
		}
	}
	queries.Store(0)

	return client.ActingAs(&user), &queries
}

// Not parallel: it replaces the default logger, which other tests also use.
func TestAdviceIsLoggedOnce(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	said := func() int { return strings.Count(logged.String(), "no index for sorting by name") }

	client, _ := tagged(t, "true")
	const path = "/admin/api/v1/resources/tags/records"
	// Sorted by the key, which has one.
	client.GetJSON(path).AssertOK()
	if said() != 0 {
		t.Fatalf("by the key: %s", logged.String())
	}
	client.GetJSON(path + "?sort=name").AssertOK()
	client.GetJSON(path + "?sort=-name").AssertOK()
	if said() != 1 || !strings.Contains(logged.String(), `t.Index(\"name\")`) {
		t.Errorf("said %d times: %s", said(), logged.String())
	}
}

func TestWithoutDebugNothingIsRead(t *testing.T) {
	t.Parallel()

	counted := func(debug string) int64 {
		client, queries := tagged(t, debug)
		client.GetJSON("/admin/api/v1/resources/tags/records?sort=name").AssertOK()

		return queries.Load()
	}
	// With it off, the list costs what it did before; with it on, the table is
	// looked at once.
	if off, on := counted("false"), counted("true"); off >= on {
		t.Errorf("%d queries without debug, %d with", off, on)
	}
}
