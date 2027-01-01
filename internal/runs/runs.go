// Package runs works through actions and deletes over more records than a
// request can, on the queue.
package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/queue"

	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// The most expired runs one clearing removes, so that it stays short.
const clearedAtOnce = 100

// Runner is one panel's runs.
type Runner struct {
	screens []*screens.Screen
	// as is a job's context as the user's request would be, or why the user
	// may no longer open the panel.
	as func(ctx context.Context, user string) (context.Context, error)
}

// New returns a Runner.
func New(screens []*screens.Screen, as func(ctx context.Context, user string) (context.Context, error)) *Runner {
	return &Runner{screens: screens, as: as}
}

// Start keeps a run that Screen.Ask has checked, and queues it. count is how
// many records were confirmed. It returns saved.ErrTooMany when the user has no
// room.
func (r *Runner) Start(ctx context.Context, user string, s *screens.Screen, action string, count int, asked screens.Asked, input []byte) (saved.Run, error) {
	// Old reports that can't be removed now don't stand in the way of a new run.
	if err := r.Clear(ctx); err != nil {
		laravel.Report(ctx, err)
	}

	what, err := json.Marshal(asked)
	if err != nil {
		return saved.Run{}, fmt.Errorf("wheelhouse: keeping what to run on: %w", err)
	}
	kept, err := saved.AddRun(ctx, user, saved.Run{
		Resource: s.Slug, Action: action, Locale: lang.Locale(ctx), Asked: string(what), Input: string(input),
		State: saved.RunWaiting, Total: count,
	})
	if err != nil {
		return saved.Run{}, err
	}
	if _, err := queue.Dispatch(ctx, Run{ID: kept.ID}); err != nil {
		_, ended := saved.EndRun(ctx, kept.ID, saved.RunFailed, "", date.Now(ctx))

		return saved.Run{}, errors.Join(fmt.Errorf("wheelhouse: queuing a run: %w", err), ended, saved.RemoveRun(ctx, user, kept.ID))
	}

	return kept, nil
}

// Stop ends one of the user's runs at the record it is on. One that is over is
// left as it is.
func (r *Runner) Stop(ctx context.Context, user string, id int64) error {
	if _, err := saved.RunOf(ctx, user, id); err != nil {
		return err
	}

	return end(ctx, id, saved.RunStopped, "")
}

// Clear removes runs whose time is up.
func (r *Runner) Clear(ctx context.Context) error {
	return saved.ClearRuns(ctx, date.Now(ctx), clearedAtOnce)
}
