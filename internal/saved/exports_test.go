package saved_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// waiting is an export that expires in an hour.
func waiting(ctx context.Context, name string) saved.Export {
	return saved.Export{
		Resource: "products", Format: "csv", Name: name, Path: "wheelhouse/exports/" + name,
		Locale: "en", Asked: `{"columns":["name"]}`, State: saved.Waiting, ExpiresAt: date.Now(ctx).Add(time.Hour),
	}
}

func add(t *testing.T, ctx context.Context, user, name string) saved.Export {
	t.Helper()

	e, err := saved.AddExport(ctx, user, waiting(ctx, name))
	if err != nil {
		t.Fatal(err)
	}

	return e
}

func names(t *testing.T, ctx context.Context, user string) []string {
	t.Helper()

	exports, err := saved.Exports(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range exports {
		out = append(out, e.Name)
	}

	return out
}

func TestAnExportIsItsOwnersAlone(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, wheelhouse.New[testapp.User]()).Context()
	mine := add(t, ctx, "abc", "first")
	add(t, ctx, "abc", "second")
	theirs := add(t, ctx, "ABC", "third")

	if got := names(t, ctx, "abc"); len(got) != 2 || got[0] != "second" || got[1] != "first" {
		t.Errorf("abc has %q", got)
	}
	if got := names(t, ctx, "ABC"); len(got) != 1 || got[0] != "third" {
		t.Errorf("ABC has %q", got)
	}
	if _, err := saved.ExportOf(ctx, "abc", theirs.ID); !db.IsNotFound(err) {
		t.Errorf("abc reading ABC's export: %v", err)
	}
	got, err := saved.ExportOf(ctx, "abc", mine.ID)
	if err != nil || got.User != "abc" || got.Name != "first" || got.Asked != mine.Asked || got.State != saved.Waiting || got.Locale != "en" {
		t.Errorf("got %+v, %v", got, err)
	}
	if got.ExpiresAt.Sub(mine.ExpiresAt).Abs() > time.Second || got.CreatedAt.IsZero() {
		t.Errorf("times: %+v", got)
	}
}

func TestAPersonHasThreeUnfinishedExports(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, wheelhouse.New[testapp.User]()).Context()
	first := add(t, ctx, "1", "a")
	add(t, ctx, "1", "b")
	add(t, ctx, "1", "c")
	if _, err := saved.AddExport(ctx, "1", waiting(ctx, "d")); !errors.Is(err, saved.ErrTooMany) {
		t.Fatalf("a fourth: %v", err)
	}
	add(t, ctx, "2", "theirs")

	// A finished one makes room.
	first.State = saved.Ready
	if err := saved.UpdateExport(ctx, first); err != nil {
		t.Fatal(err)
	}
	add(t, ctx, "1", "d")
	if got := names(t, ctx, "1"); len(got) != 4 {
		t.Errorf("got %q", got)
	}
}

func TestAPersonKeepsTwentyExports(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, wheelhouse.New[testapp.User]()).Context()
	for range saved.MostExports {
		e := add(t, ctx, "1", "kept")
		e.State = saved.Failed
		if err := saved.UpdateExport(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := saved.AddExport(ctx, "1", waiting(ctx, "more")); !errors.Is(err, saved.ErrTooMany) {
		t.Fatalf("one more: %v", err)
	}
	if got := names(t, ctx, "1"); len(got) != saved.MostExports {
		t.Errorf("%d kept", len(got))
	}
}

func TestAnExportIsUpdatedAndRemoved(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, wheelhouse.New[testapp.User]()).Context()
	e := add(t, ctx, "1", "a")
	e.State, e.Done, e.Total, e.Size, e.Problem = saved.Running, 2, 5, 90, "why"
	// Twice, since some databases count a row that didn't change as none.
	for range 2 {
		if err := saved.UpdateExport(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := saved.AnyExport(ctx, e.ID)
	if err != nil || got.State != saved.Running || got.Done != 2 || got.Total != 5 || got.Size != 90 || got.Problem != "why" || got.User != "1" {
		t.Errorf("got %+v, %v", got, err)
	}

	if err := saved.RemoveExport(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := saved.UpdateExport(ctx, e); !db.IsNotFound(err) {
		t.Errorf("updating a removed one: %v", err)
	}
	if _, err := saved.AnyExport(ctx, e.ID); !db.IsNotFound(err) {
		t.Errorf("reading a removed one: %v", err)
	}
}

func TestAnExpiredExportIsNotListed(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	client.TravelTo(time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC))
	ctx := client.Context()
	for _, name := range []string{"a", "b", "c"} {
		add(t, ctx, "1", name)
	}

	if found, err := saved.ExpiredExports(ctx, date.Now(ctx), 10); err != nil || len(found) != 0 {
		t.Fatalf("got %+v, %v", found, err)
	}
	client.TravelTo(time.Date(2030, 1, 1, 14, 0, 0, 0, time.UTC))
	if got := names(t, ctx, "1"); len(got) != 0 {
		t.Errorf("listed %q", got)
	}
	found, err := saved.ExpiredExports(ctx, date.Now(ctx), 2)
	if err != nil || len(found) != 2 || found[0].Path == "" {
		t.Errorf("got %+v, %v", found, err)
	}
	// Expired ones don't count against their owner.
	add(t, ctx, "1", "d")
}
