package runs_test

import (
	"context"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func heap() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	return stats.HeapAlloc
}

// committing is a shop whose writes commit, as a worker's do. In a test's one
// transaction PostgreSQL can't prune what a run keeps updating, so each record
// would cost more than the last.
func committing(t *testing.T) shop {
	t.Helper()

	given := testapp.DatabaseURL()
	if strings.HasPrefix(given, "sqlite:") {
		return start(t)
	}
	at, err := url.Parse(given)
	if err != nil {
		t.Fatal("WHEELHOUSE_TEST_DATABASE_URL isn't a URL")
	}
	server, err := db.Open(db.Config{URL: given}, testapp.Options(nil).Drivers...)
	if err != nil {
		t.Fatal(err)
	}
	const name = "wheelhouse_scale"
	drop := func() {
		if _, err := server.Unprepared(context.Background(), "drop database if exists "+name+" with (force)"); err != nil {
			t.Error(err)
		}
	}
	// Registered before the client, so that the database goes after it.
	t.Cleanup(func() {
		drop()
		_ = server.Close()
	})
	drop()
	if _, err := server.Unprepared(context.Background(), "create database "+name); err != nil {
		t.Fatal(err)
	}
	at.Path = "/" + name
	migrate := func(client *laraveltest.Client) { client.Command("migrate --force").AssertSuccessful() }

	return launch(t, migrate, laraveltest.Env(map[string]string{"DATABASE_URL": at.String()}))
}

// The most a run takes, in little memory.
func TestARunOver100000Records(t *testing.T) {
	if os.Getenv("WHEELHOUSE_SCALE") != "1" {
		t.Skip("set WHEELHOUSE_SCALE=1 to run over 100,000 records")
	}
	const records = screens.MostQueued
	if dialect := os.Getenv("WHEELHOUSE_TEST_DIALECT"); dialect != "" && dialect != "sqlite" && dialect != "postgres" {
		t.Skip("measured on SQLite and PostgreSQL")
	}

	sh := committing(t)
	ctx := sh.client.Context()
	row := db.Values{
		"name": "p", "status": string(testapp.Draft), "price_amount": 1, "price_currency": "EUR",
		"stock": 1, "active": true, "cost_note": "", "created_at": date.Now(ctx), "updated_at": date.Now(ctx),
	}
	rows := make([]db.Values, 500)
	for i := range rows {
		rows[i] = row
	}
	for range records / len(rows) {
		if err := db.Table("products").Insert(ctx, rows...); err != nil {
			t.Fatal(err)
		}
	}
	var acted int
	var peak uint64
	sh.w.on(func(context.Context, *testapp.Product) error {
		if acted++; acted%500 == 0 {
			peak = max(peak, heap())
		}

		return nil
	})
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, records)

	runtime.GC()
	before := time.Now() //nolint:forbidigo // measures the real clock
	got := sh.row(t, run.ID)
	for got.State == saved.RunWaiting || got.State == saved.RunRunning {
		handled := got.Handled
		attempt := sh.client.Attempt(job(t, queued))
		if got = sh.row(t, run.ID); got.Handled == handled && got.State == saved.RunRunning {
			t.Fatalf("it stopped moving after %d: %v", handled, attempt.Err)
		}
	}
	took := time.Since(before) //nolint:forbidigo // measures the real clock

	t.Logf("%d records in %v, heap %d MB at most", got.Done, took, peak>>20)
	if got.State != saved.RunDone || got.Done != records {
		t.Errorf("got %+v", got)
	}
	if took > 5*time.Minute || peak > 50<<20 {
		t.Errorf("took %v with %d MB", took, peak>>20)
	}
}
