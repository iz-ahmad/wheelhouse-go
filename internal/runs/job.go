package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

const (
	// How many keys are read at once, and how often the user's rights to the
	// resource are asked again.
	batched = 500
	// How long one job works before it queues the next, behind other jobs.
	slice = 2 * time.Minute
	// How long a report is kept.
	reportKept = 7 * 24 * time.Hour
	// This many unexpected errors in a row end a run, and the first ones of a
	// run are reported.
	mostInARow, mostReported = 10, 10
	// A report lists this many refusals, and stays small enough to keep.
	mostRefusals, longestRefusals = 50, 60_000
	longestTitle, longestMessage  = 100, 200
)

// Run is the job that works through one run.
type Run struct{ ID int64 }

// JobName implements queue.Named.
func (Run) JobName() string { return "wheelhouse.run" }

// JobOptions gives each turn of a run a day to be taken up, and stops it after
// three errors.
func (Run) JobOptions() queue.Options {
	return queue.Options{
		RetryFor: 24 * time.Hour, MaxErrors: 3, Timeout: 10 * time.Minute,
		Backoff: []time.Duration{10 * time.Second, time.Minute},
	}
}

// Handle works through the records.
func (j Run) Handle(ctx context.Context) error {
	return laravel.ServicesOf[*Runner](ctx).run(ctx, j.ID)
}

// Failed tells the owner it couldn't go on. Why stays with the queue's errors.
func (j Run) Failed(ctx context.Context, _ error) error {
	return laravel.ServicesOf[*Runner](ctx).failed(ctx, j.ID)
}

// Clear is the job that removes expired runs.
type Clear struct{}

// JobName implements queue.Named.
func (Clear) JobName() string { return "wheelhouse.clear-runs" }

// Handle removes them.
func (Clear) Handle(ctx context.Context) error {
	return laravel.ServicesOf[*Runner](ctx).Clear(ctx)
}

// work is one turn at a run.
type work struct {
	runner *Runner
	// run is as it was last saved.
	run     saved.Run
	asked   screens.Asked
	started time.Time
	inARow  int
}

func (r *Runner) run(ctx context.Context, id int64) error {
	found, err := saved.AnyRun(ctx, id)
	switch {
	case db.IsNotFound(err):
		return nil
	case err != nil:
		return err
	}
	if going, err := saved.BeginRun(ctx, id); !going {
		return err
	}
	ctx = lang.WithLocale(ctx, found.Locale)

	w := work{runner: r, run: found, started: date.Now(ctx)}
	if err := json.Unmarshal([]byte(found.Asked), &w.asked); err != nil {
		return fmt.Errorf("wheelhouse: reading what to run on: %w", err)
	}
	for {
		if over, err := w.batch(ctx); over || err != nil {
			return err
		}
	}
}

// batch does the next records. over says the turn is.
func (w *work) batch(ctx context.Context) (over bool, err error) {
	// Everything is asked again: what was allowed then may not be now.
	as, s, err := w.runner.allowed(ctx, w.run)
	if _, denied := errors.AsType[*auth.Denial](err); denied {
		return true, end(ctx, w.run.ID, saved.RunStopped, lang.Get(ctx, "You may no longer do this."))
	}
	if err != nil {
		return true, err
	}
	var keys []string
	// Never more than was confirmed, whatever matches by now.
	if left := w.run.Total - w.run.Handled; left > 0 {
		keys, err = s.Batch(as, w.asked, w.run.LastKey, min(batched, left))
		if refused, ok := errors.AsType[*screens.Refused](err); ok {
			return true, w.changed(as, refused.Message)
		}
		if err != nil {
			return true, err
		}
	}
	if len(keys) == 0 {
		return true, end(ctx, w.run.ID, saved.RunDone, "")
	}
	for _, key := range keys {
		if over, err := w.one(as, s, key); over || err != nil {
			return true, err
		}
		if date.Now(ctx).Sub(w.started) >= slice {
			// A released job keeps its place, and the database queue would take
			// it again before anything queued since.
			_, err := queue.Dispatch(ctx, Run{ID: w.run.ID})

			return true, err
		}
	}

	return false, nil
}

// changed stops a run whose list is another one now.
func (w *work) changed(as context.Context, why string) error {
	if w.run.Handled > 0 {
		why = lang.Get(as, "The list changed while this was running, so it stopped. What was done stays done.")
	} else {
		laravel.Report(as, fmt.Errorf("wheelhouse: run %d of %s stopped before its first record: the job can't read the list as the request did. The policy's Scope or the tab may read a value a job doesn't have, or one that changes: see docs/exports.md", w.run.ID, w.run.Resource))
	}

	return end(as, w.run.ID, saved.RunStopped, why)
}

// allowed is the owner's context and the resource's screen, or a denial.
func (r *Runner) allowed(ctx context.Context, run saved.Run) (context.Context, *screens.Screen, error) {
	as, err := r.as(ctx, run.User)
	if err != nil {
		return ctx, nil, err
	}
	i := slices.IndexFunc(r.screens, func(s *screens.Screen) bool { return s.Slug == run.Resource })
	if i < 0 || !r.screens[i].Queueable(run.Action) {
		return ctx, nil, &auth.Denial{}
	}

	return as, r.screens[i], r.screens[i].MayViewAny(as)
}

// one does a record, and saves where the run has got to with it.
func (w *work) one(ctx context.Context, s *screens.Screen, key string) (over bool, err error) {
	next := w.run
	next.Handled++
	next.LastKey = key
	next.Done++
	var saving error
	title, err := s.One(ctx, w.run.Action, []byte(w.run.Input), key, func(ctx context.Context) error {
		// In the record's transaction: both happen or neither.
		saving = saved.AdvanceRun(ctx, next, w.run.Handled)

		return saving
	})
	switch {
	case errors.Is(err, saved.ErrMoved):
		// Stopped, or another worker has it. The record was taken back.
		return true, nil
	case err == nil:
		w.run, w.inARow = next, 0

		return false, nil
	case ctx.Err() != nil:
		return true, ctx.Err()
	case saving != nil:
		return true, saving
	}

	return w.undone(ctx, s, key, title, err)
}

// undone counts a record that was not done, whose transaction was taken back.
func (w *work) undone(ctx context.Context, s *screens.Screen, key, title string, cause error) (over bool, err error) {
	next := w.run
	next.Handled++
	next.LastKey = key

	var became screens.Report
	if became.Add(key, title, cause) {
		w.inARow = 0
		next.NotApplicable += became.NotApplicable
		next.Gone += became.Gone
		next.Refused += len(became.Failures)
	} else {
		w.inARow++
		next.Failed++
		became.Failures = []screens.Failure{{Key: key, Title: title, Message: lang.Get(ctx, "Something went wrong with this record.")}}
		if w.run.Failed < mostReported {
			// As a 500: the framework leaves a 404 unreported, and here it is a fault.
			laravel.Report(ctx, &web.Error{Status: http.StatusInternalServerError,
				Err: fmt.Errorf("wheelhouse: %s's action %q on %s: %w", s.Slug, w.run.Action, key, cause)})
		}
	}
	if next.Refusals, err = noted(w.run.Refusals, became.Failures); err != nil {
		return true, err
	}

	err = saved.AdvanceRun(ctx, next, w.run.Handled)
	if errors.Is(err, saved.ErrMoved) {
		// A commit that answered with an error may have happened: then the run
		// goes on from what was saved.
		current, err := saved.AnyRun(ctx, w.run.ID)
		if err == nil && current.State == saved.RunRunning {
			return true, queue.Release(time.Minute)
		}
		if db.IsNotFound(err) {
			return true, nil
		}

		return true, err
	}
	if err != nil {
		return true, err
	}
	w.run = next
	if w.inARow >= mostInARow {
		return true, end(ctx, w.run.ID, saved.RunFailed, lang.Get(ctx, "It stopped after 10 records in a row failed. The reason was reported."))
	}

	return false, nil
}

// noted adds refusals to the ones kept, up to what a report holds.
func noted(kept string, more []screens.Failure) (string, error) {
	if len(more) == 0 {
		return kept, nil
	}
	var list []saved.Refusal
	if kept != "" {
		if err := json.Unmarshal([]byte(kept), &list); err != nil {
			return "", fmt.Errorf("wheelhouse: reading a run's report: %w", err)
		}
	}
	for _, f := range more {
		if len(list) >= mostRefusals {
			break
		}
		list = append(list, saved.Refusal{Key: f.Key, Title: cut(f.Title, longestTitle), Message: cut(f.Message, longestMessage)})
		text, err := json.Marshal(list)
		if err != nil {
			return "", fmt.Errorf("wheelhouse: keeping a run's report: %w", err)
		}
		if len(text) > longestRefusals {
			return kept, nil
		}
		kept = string(text)
	}

	return kept, nil
}

func cut(text string, most int) string {
	if runes := []rune(text); len(runes) > most {
		return string(runes[:most])
	}

	return text
}

// end ends a run that hasn't, and keeps its report.
func end(ctx context.Context, id int64, state saved.RunState, why string) error {
	_, err := saved.EndRun(ctx, id, state, why, date.Now(ctx).Add(reportKept))

	return err
}

func (r *Runner) failed(ctx context.Context, id int64) error {
	found, err := saved.AnyRun(ctx, id)
	switch {
	case db.IsNotFound(err):
		return nil
	case err != nil:
		return err
	}
	ctx = lang.WithLocale(ctx, found.Locale)

	return end(ctx, id, saved.RunFailed, lang.Get(ctx, "It couldn't go on. What was done stays done."))
}
