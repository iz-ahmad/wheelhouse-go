package exports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/number"
	"go.laravel.com/queue"
	"go.laravel.com/task"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
)

// Run is the job that writes one export's file.
type Run struct{ ID int64 }

// JobName implements queue.Named.
func (Run) JobName() string { return "wheelhouse.export" }

// JobOptions gives one long attempt: a second would write the same file.
func (Run) JobOptions() queue.Options { return queue.Options{Tries: 1, Timeout: 30 * time.Minute} }

// Handle writes the file.
func (j Run) Handle(ctx context.Context) error {
	return laravel.ServicesOf[*Runner](ctx).run(ctx, j.ID)
}

// Failed tells the owner it didn't work. Why stays with the queue's errors.
func (j Run) Failed(ctx context.Context, _ error) error {
	return laravel.ServicesOf[*Runner](ctx).failed(ctx, j.ID)
}

// Clear is the job that removes expired exports.
type Clear struct{}

// JobName implements queue.Named.
func (Clear) JobName() string { return "wheelhouse.clear-exports" }

// Handle removes them.
func (Clear) Handle(ctx context.Context) error {
	return laravel.ServicesOf[*Runner](ctx).Clear(ctx)
}

// writing is an export that hasn't ended, or false for one that has or is gone.
func writing(ctx context.Context, id int64) (saved.Export, bool, error) {
	e, err := saved.AnyExport(ctx, id)
	switch {
	case db.IsNotFound(err):
		return saved.Export{}, false, nil
	case err != nil:
		return saved.Export{}, false, err
	}

	return e, e.State == saved.Waiting || e.State == saved.Running, nil
}

func (r *Runner) run(ctx context.Context, id int64) error {
	e, unfinished, err := writing(ctx, id)
	if !unfinished {
		return err
	}
	ctx = lang.WithLocale(ctx, e.Locale)

	// Everything is asked again: what was allowed then may not be now.
	ctx, s, err := r.allowed(ctx, e)
	if _, denied := errors.AsType[*auth.Denial](err); denied {
		return r.end(ctx, e, lang.Get(ctx, "You may no longer export this."))
	}
	if err != nil {
		return err
	}

	var what asked
	if err := json.Unmarshal([]byte(e.Asked), &what); err != nil {
		return fmt.Errorf("wheelhouse: reading what to export: %w", err)
	}
	export := screens.Export{
		Request: screens.Request{Tab: what.Tab, Search: what.Search, Sort: what.Sort, Filters: what.Filters, Where: what.Where},
		Columns: what.Columns, Format: sheet.Format(e.Format),
	}

	// A filter or tab that no longer applies would put more in the file.
	narrowed, err := s.Narrowing(ctx, export.Request)
	// An advanced filter is refused rather than left out.
	if refused, ok := errors.AsType[*screens.Refused](err); ok {
		return r.end(ctx, e, refused.Message)
	}
	if err != nil {
		return err
	}
	if !slices.Equal(narrowed, what.Narrowed) {
		return r.end(ctx, e, lang.Get(ctx, "The list's filters can't be applied as they were. Export again."))
	}

	keys, more, err := s.Exported(ctx, export, sheet.MostRows)
	refused, told := errors.AsType[*screens.Refused](err)
	answered, gave := errors.AsType[*web.Error](err)
	switch {
	case told:
		return r.end(ctx, e, refused.Message)
	case gave:
		return r.end(ctx, e, answered.Message)
	case err != nil:
		return err
	case more:
		return r.end(ctx, e, lang.Get(ctx, "More than :count records match. Narrow the list and export again.", "count", number.Format(sheet.MostRows)))
	}

	// So would a Scope or tab that reads what only the request carried. Asked
	// after the keys are read, so that a query that fails is reported as one.
	shape, err := s.Shape(ctx, export.Request)
	if err != nil {
		return err
	}
	if shape != what.Shape {
		laravel.Report(ctx, fmt.Errorf("wheelhouse: export %d of %s refused: the job's query differs from the request's, so the policy's Scope or the tab reads a value a job doesn't have, or one that changes: see docs/exports.md", e.ID, e.Resource))

		return r.end(ctx, e, lang.Get(ctx, "This list can't be prepared in the background. Narrow it and export again."))
	}

	e.State, e.Total = saved.Running, len(keys)
	if err := saved.UpdateExport(ctx, e); err != nil {
		return gone(err)
	}

	return r.write(ctx, s, e, export, keys)
}

// allowed is the owner's context and the resource's screen, or a denial.
func (r *Runner) allowed(ctx context.Context, e saved.Export) (context.Context, *screens.Screen, error) {
	as, err := r.as(ctx, e.User)
	if err != nil {
		return ctx, nil, err
	}
	i := slices.IndexFunc(r.screens, func(s *screens.Screen) bool { return s.Slug == e.Resource })
	if i < 0 {
		return ctx, nil, &auth.Denial{}
	}

	return as, r.screens[i], r.screens[i].MayExport(as)
}

func (r *Runner) write(ctx context.Context, s *screens.Screen, e saved.Export, export screens.Export, keys []any) error {
	read, write := io.Pipe()
	written := &counted{Reader: read}
	var saidAt time.Time

	err := task.Run(ctx,
		func(ctx context.Context) error {
			err := s.WriteExport(ctx, export, keys, write, func(done int) error {
				e.Done = done
				// At most once a second, and always at the end.
				if now := date.Now(ctx); done == len(keys) || now.Sub(saidAt) >= time.Second {
					saidAt = now

					return saved.UpdateExport(ctx, e)
				}

				return nil
			})
			_ = write.CloseWithError(err) // It never fails.

			return err
		},
		func(ctx context.Context) error {
			err := r.Disk(ctx).WriteStream(ctx, e.Path, written)
			_ = read.CloseWithError(err) // It never fails.

			return err
		},
	)
	if err == nil {
		e.State, e.Size, e.ExpiresAt = saved.Ready, written.n, date.Now(ctx).Add(r.keep)
		err = saved.UpdateExport(ctx, e)
	}
	if err == nil {
		return nil
	}
	// Removed while it was written, which is its owner's wish and no failure.
	if deleted := r.delete(ctx, e.Path); deleted != nil {
		return errors.Join(gone(err), deleted)
	}

	return gone(err)
}

// gone ends a job whose export was removed.
func gone(err error) error {
	if db.IsNotFound(err) {
		return nil
	}

	return fmt.Errorf("wheelhouse: writing an export: %w", err)
}

// end fails an export with a reason its owner can read.
func (r *Runner) end(ctx context.Context, e saved.Export, why string) error {
	e.State, e.Problem, e.ExpiresAt = saved.Failed, why, date.Now(ctx).Add(r.keep)
	if err := saved.UpdateExport(ctx, e); err != nil {
		return gone(err)
	}

	return nil
}

func (r *Runner) failed(ctx context.Context, id int64) error {
	e, unfinished, err := writing(ctx, id)
	if !unfinished {
		return err
	}
	ctx = lang.WithLocale(ctx, e.Locale)

	return errors.Join(r.delete(ctx, e.Path), r.end(ctx, e, lang.Get(ctx, "The export couldn't be made. Try again.")))
}

type counted struct {
	io.Reader
	n int64
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.n += int64(n)

	return n, err
}
