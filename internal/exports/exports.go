// Package exports writes the lists that are too long to download at once, on
// the queue, and keeps their files until their time is up.
package exports

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// The most expired exports one clearing removes, so that it stays short.
const clearedAtOnce = 100

// Runner is one panel's exports.
type Runner struct {
	screens []*screens.Screen
	// as is a job's context as the user's request would be, or why the user
	// may no longer open the panel.
	as   func(ctx context.Context, user string) (context.Context, error)
	disk string
	keep time.Duration
}

// New returns a Runner that keeps files on disk, or on the default disk when
// disk is empty.
func New(screens []*screens.Screen, as func(ctx context.Context, user string) (context.Context, error), disk string, keep time.Duration) *Runner {
	return &Runner{screens: screens, as: as, disk: disk, keep: keep}
}

// asked is what of a list the job writes. A selection is never queued.
type asked struct {
	Tab     string   `json:"tab,omitempty"`
	Search  string   `json:"search,omitempty"`
	Sort    string   `json:"sort,omitempty"`
	Filters []string `json:"filters,omitempty"`
	Columns []string `json:"columns,omitempty"`
	// Narrowed is what of that narrowed the list its owner saw.
	Narrowed []string `json:"narrowed,omitempty"`
}

// Start keeps the export and queues it. The caller says whether the user may
// export the resource. It returns saved.ErrTooMany when the user has no room.
func (r *Runner) Start(ctx context.Context, user string, s *screens.Screen, e screens.Export) (saved.Export, error) {
	// Old files that can't be deleted now don't stand in the way of a new one.
	if err := r.Clear(ctx); err != nil {
		laravel.Report(ctx, err)
	}

	narrowed, err := s.Narrowing(ctx, e.Request)
	if err != nil {
		return saved.Export{}, err
	}
	what, err := json.Marshal(asked{
		Tab: e.Request.Tab, Search: e.Request.Search, Sort: e.Request.Sort,
		Filters: e.Request.Filters, Columns: e.Columns, Narrowed: narrowed,
	})
	if err != nil {
		return saved.Export{}, fmt.Errorf("wheelhouse: keeping what to export: %w", err)
	}
	random := make([]byte, 16)
	rand.Read(random) // It never fails.

	kept, err := saved.AddExport(ctx, user, saved.Export{
		Resource: s.Slug, Format: string(e.Format), Name: s.ExportName(ctx, e.Format),
		Path:   "wheelhouse/exports/" + hex.EncodeToString(random) + "." + string(e.Format),
		Locale: lang.Locale(ctx), Asked: string(what), State: saved.Waiting,
		ExpiresAt: date.Now(ctx).Add(r.keep),
	})
	if err != nil {
		return saved.Export{}, err
	}
	if _, err := queue.Dispatch(ctx, Run{ID: kept.ID}); err != nil {
		return saved.Export{}, errors.Join(fmt.Errorf("wheelhouse: queuing an export: %w", err), r.forget(ctx, kept))
	}

	return kept, nil
}

// Remove deletes one of the user's exports and its file. A job that is writing
// it stops.
func (r *Runner) Remove(ctx context.Context, user string, id int64) error {
	e, err := saved.ExportOf(ctx, user, id)
	if err != nil {
		return err
	}
	if err := r.forget(ctx, e); err != nil {
		return err
	}
	if e.State == saved.Ready {
		return nil
	}

	// The job may have finished the file between the two deletes.
	return r.delete(ctx, e.Path)
}

// Clear removes exports whose time is up.
func (r *Runner) Clear(ctx context.Context) error {
	found, err := saved.ExpiredExports(ctx, date.Now(ctx), clearedAtOnce)
	if err != nil {
		return err
	}
	var failed []error
	for _, e := range found {
		failed = append(failed, r.forget(ctx, e))
	}

	return errors.Join(failed...)
}

// forget deletes the file before the row, so that no file is left that nothing
// names.
func (r *Runner) forget(ctx context.Context, e saved.Export) error {
	if err := r.delete(ctx, e.Path); err != nil {
		return err
	}

	return saved.RemoveExport(ctx, e.ID)
}

func (r *Runner) delete(ctx context.Context, path string) error {
	if err := r.files(ctx).Delete(ctx, path); err != nil {
		return fmt.Errorf("wheelhouse: deleting an export's file: %w", err)
	}

	return nil
}

func (r *Runner) files(ctx context.Context) *storage.Disk {
	if r.disk == "" {
		return storage.From(ctx)
	}

	return storage.Use(r.disk)
}
