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

func queued(action string) saved.Run {
	return saved.Run{
		Resource: "products", Action: action, Locale: "en", Asked: `{"tab":"all"}`, Input: `{"note":"secret"}`,
		State: saved.RunWaiting, Total: 3,
	}
}

func addRun(t *testing.T, ctx context.Context, user, action string) saved.Run {
	t.Helper()

	r, err := saved.AddRun(ctx, user, queued(action))
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func anyRun(t *testing.T, ctx context.Context, id int64) saved.Run {
	t.Helper()

	r, err := saved.AnyRun(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func actions(t *testing.T, ctx context.Context, user string) []string {
	t.Helper()

	runs, err := saved.Runs(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range runs {
		out = append(out, r.Action)
	}

	return out
}

func runsOf(t *testing.T) context.Context {
	t.Helper()

	return testapp.New(t, wheelhouse.New[testapp.User]()).Context()
}

func TestRunsArePersonal(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	mine := addRun(t, ctx, "abc", "first")
	addRun(t, ctx, "abc", "second")
	theirs := addRun(t, ctx, "ABC", "third")

	if got := actions(t, ctx, "abc"); len(got) != 2 || got[0] != "second" || got[1] != "first" {
		t.Errorf("abc has %q", got)
	}
	if got := actions(t, ctx, "ABC"); len(got) != 1 || got[0] != "third" {
		t.Errorf("ABC has %q", got)
	}
	if _, err := saved.RunOf(ctx, "abc", theirs.ID); !db.IsNotFound(err) {
		t.Errorf("abc reading ABC's run: %v", err)
	}
	got, err := saved.RunOf(ctx, "abc", mine.ID)
	if err != nil || got.User != "abc" || got.Action != "first" || got.Asked != mine.Asked || got.Input != mine.Input ||
		got.State != saved.RunWaiting || got.Total != 3 || got.Locale != "en" {
		t.Errorf("got %+v, %v", got, err)
	}
	if left := got.ExpiresAt.Sub(date.Now(ctx)); left < 29*24*time.Hour {
		t.Errorf("an unfinished run expires in %s", left)
	}
}

// The list is asked for every few seconds, and what was asked for and entered
// can each be 60,000 bytes.
func TestListedRunsCarryNeitherTheQueryNorTheInput(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	addRun(t, ctx, "abc", "first")

	runs, err := saved.Runs(ctx, "abc")
	if err != nil || len(runs) != 1 || runs[0].Asked != "" || runs[0].Input != "" || runs[0].Total != 3 {
		t.Errorf("got %+v, %v", runs, err)
	}
	for user, want := range map[string]bool{"abc": true, "other": false} {
		if has, err := saved.HasRuns(ctx, user); err != nil || has != want {
			t.Errorf("%s: got %v, %v", user, has, err)
		}
	}
}

func TestThreeUnfinishedRuns(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	first := addRun(t, ctx, "a", "one")
	addRun(t, ctx, "a", "two")
	addRun(t, ctx, "a", "three")
	if _, err := saved.AddRun(ctx, "a", queued("four")); !errors.Is(err, saved.ErrTooMany) {
		t.Fatalf("a fourth: %v", err)
	}
	if got := actions(t, ctx, "a"); len(got) != 3 {
		t.Errorf("after the refusal: %q", got)
	}
	addRun(t, ctx, "b", "one")

	if _, err := saved.EndRun(ctx, first.ID, saved.RunDone, "", date.Now(ctx).Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	addRun(t, ctx, "a", "four")
}

func TestAdvancingFromAnOldPosition(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	r := addRun(t, ctx, "a", "one")
	moved := r
	moved.Handled, moved.Done, moved.LastKey = 1, 1, "7"

	// A run that hasn't begun doesn't move.
	if err := saved.AdvanceRun(ctx, moved, 0); !errors.Is(err, saved.ErrMoved) {
		t.Fatalf("before it began: %v", err)
	}
	if ok, err := saved.BeginRun(ctx, r.ID); !ok || err != nil {
		t.Fatalf("beginning: %v, %v", ok, err)
	}
	if ok, err := saved.BeginRun(ctx, r.ID); !ok || err != nil {
		t.Fatalf("beginning one that runs: %v, %v", ok, err)
	}
	if err := saved.AdvanceRun(ctx, moved, 0); err != nil {
		t.Fatal(err)
	}

	late := r
	late.Handled, late.Failed, late.LastKey = 1, 1, "7"
	if err := saved.AdvanceRun(ctx, late, 0); !errors.Is(err, saved.ErrMoved) {
		t.Fatalf("from an old position: %v", err)
	}
	if got := anyRun(t, ctx, r.ID); got.Handled != 1 || got.Done != 1 || got.Failed != 0 || got.LastKey != "7" || got.State != saved.RunRunning {
		t.Errorf("got %+v", got)
	}
}

func TestAStoppedRunCannotAdvance(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	r := addRun(t, ctx, "a", "one")
	if _, err := saved.BeginRun(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := saved.EndRun(ctx, r.ID, saved.RunStopped, "", date.Now(ctx).Add(time.Hour)); !ok || err != nil {
		t.Fatalf("stopping: %v, %v", ok, err)
	}
	moved := r
	moved.Handled, moved.Done = 1, 1
	if err := saved.AdvanceRun(ctx, moved, 0); !errors.Is(err, saved.ErrMoved) {
		t.Errorf("advancing a stopped run: %v", err)
	}
	if ok, err := saved.BeginRun(ctx, r.ID); ok || err != nil {
		t.Errorf("beginning a stopped run: %v, %v", ok, err)
	}
	if ok, err := saved.EndRun(ctx, r.ID, saved.RunDone, "", date.Now(ctx).Add(time.Hour)); ok || err != nil {
		t.Errorf("ending it twice: %v, %v", ok, err)
	}
}

func TestEndingARunErasesItsInput(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	r := addRun(t, ctx, "a", "one")
	expires := date.Now(ctx).Add(48 * time.Hour)
	if ok, err := saved.EndRun(ctx, r.ID, saved.RunFailed, "It broke.", expires); !ok || err != nil {
		t.Fatalf("ending: %v, %v", ok, err)
	}
	got := anyRun(t, ctx, r.ID)
	if got.Input != "" || got.State != saved.RunFailed || got.Problem != "It broke." || got.ExpiresAt.Sub(expires).Abs() > time.Second {
		t.Errorf("got %+v", got)
	}
}

func TestOnlyAnEndedRunIsRemoved(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	r := addRun(t, ctx, "a", "one")
	if err := saved.RemoveRun(ctx, "a", r.ID); !errors.Is(err, saved.ErrMoved) {
		t.Fatalf("removing a waiting run: %v", err)
	}
	if _, err := saved.EndRun(ctx, r.ID, saved.RunDone, "", date.Now(ctx).Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := saved.RemoveRun(ctx, "b", r.ID); !db.IsNotFound(err) {
		t.Fatalf("removing another's: %v", err)
	}
	if err := saved.RemoveRun(ctx, "a", r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := saved.AnyRun(ctx, r.ID); !db.IsNotFound(err) {
		t.Errorf("after removing: %v", err)
	}
}

func TestExpiredRunsAreCleared(t *testing.T) {
	t.Parallel()

	ctx := runsOf(t)
	ended := addRun(t, ctx, "a", "ended")
	running := addRun(t, ctx, "a", "running")
	kept := addRun(t, ctx, "a", "kept")
	for id, keep := range map[int64]time.Duration{ended.ID: time.Hour, kept.ID: 72 * time.Hour} {
		if _, err := saved.EndRun(ctx, id, saved.RunDone, "", date.Now(ctx).Add(keep)); err != nil {
			t.Fatal(err)
		}
	}

	// A run that hasn't ended is never cleared, however old.
	if err := saved.ClearRuns(ctx, date.Now(ctx).Add(40*24*time.Hour), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := saved.AnyRun(ctx, ended.ID); !db.IsNotFound(err) {
		t.Errorf("the one that expired first: %v", err)
	}
	anyRun(t, ctx, kept.ID)
	if err := saved.ClearRuns(ctx, date.Now(ctx).Add(40*24*time.Hour), 100); err != nil {
		t.Fatal(err)
	}
	if _, err := saved.AnyRun(ctx, kept.ID); !db.IsNotFound(err) {
		t.Errorf("the other: %v", err)
	}
	anyRun(t, ctx, running.ID)
}
