package saved

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// ExportState is how far an export that waits for a worker has got.
type ExportState string

// The states an export goes through.
const (
	Waiting ExportState = "waiting"
	Running ExportState = "running"
	Ready   ExportState = "ready"
	Failed  ExportState = "failed"
)

// How many exports a person can have: ones not yet written, and in all.
const (
	MostUnfinished = 3
	MostExports    = 20
)

// Export is a file of a list that a job writes, and its owner fetches.
type Export struct {
	ID       int64
	User     string `db:"user_id"`
	Resource string
	Format   string
	// Name is what the browser saves it as, and Path where it is on the disk.
	Name, Path string
	Locale     string
	// Asked is what of the list to write, as JSON.
	Asked       string
	State       ExportState
	Done, Total int
	Size        int64
	// Problem is why it failed, for its owner to read.
	Problem                         string
	ExpiresAt, CreatedAt, UpdatedAt time.Time
}

func exports() *db.Query { return db.Table(exportsTable).WhereEq("panel", panel) }

// current are the user's that haven't expired.
func current(ctx context.Context, user string) *db.Query {
	return exports().WhereEq("user_id", user).Where("expires_at", ">", date.Now(ctx))
}

// Exports are the user's, newest first, without the expired ones.
func Exports(ctx context.Context, user string) ([]Export, error) {
	found, err := current(ctx, user).OrderByDesc("id").Limit(MostExports).Get[Export](ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the exports: %w", err)
	}

	return found, nil
}

// ExportOf is one of the user's. Another's is not found.
func ExportOf(ctx context.Context, user string, id int64) (Export, error) {
	e, err := exports().WhereEq("user_id", user).WhereEq("id", id).First[Export](ctx)
	if err != nil {
		return Export{}, fmt.Errorf("reading an export: %w", err)
	}

	return e, nil
}

// AnyExport is an export, whoever owns it: the job's.
func AnyExport(ctx context.Context, id int64) (Export, error) {
	e, err := exports().WhereEq("id", id).First[Export](ctx)
	if err != nil {
		return Export{}, fmt.Errorf("reading an export: %w", err)
	}

	return e, nil
}

// AddExport keeps a new export of the user's, or returns ErrTooMany.
func AddExport(ctx context.Context, user string, e Export) (Export, error) {
	now := date.Now(ctx)
	e.User, e.CreatedAt, e.UpdatedAt = user, now, now
	id, err := db.Table(exportsTable).InsertGetID(ctx, db.Values{
		"panel": panel, "user_id": user, "resource": e.Resource, "format": e.Format, "name": e.Name,
		"path": e.Path, "locale": e.Locale, "asked": e.Asked, "state": string(e.State), "done": e.Done,
		"total": e.Total, "size": e.Size, "problem": e.Problem, "expires_at": e.ExpiresAt,
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return Export{}, fmt.Errorf("saving an export: %w", err)
	}
	e.ID = id

	// Counted after the insert, so that requests sent together can't all find room.
	unfinished, err := current(ctx, user).Where("id", "<=", id).
		WhereIn("state", []string{string(Waiting), string(Running)}).Count(ctx)
	if err != nil {
		return Export{}, fmt.Errorf("counting the exports: %w", err)
	}
	kept, err := current(ctx, user).Where("id", "<=", id).Count(ctx)
	if err != nil {
		return Export{}, fmt.Errorf("counting the exports: %w", err)
	}
	if unfinished > MostUnfinished || kept > MostExports {
		if err := RemoveExport(ctx, id); err != nil {
			return Export{}, err
		}

		return Export{}, ErrTooMany
	}

	return e, nil
}

// UpdateExport saves how far an export has got. It is not found once removed.
func UpdateExport(ctx context.Context, e Export) error {
	changed, err := exports().WhereEq("id", e.ID).Update(ctx, db.Values{
		"state": string(e.State), "done": e.Done, "total": e.Total, "size": e.Size, "problem": e.Problem,
		"expires_at": e.ExpiresAt, "updated_at": date.Now(ctx),
	})
	switch {
	case err != nil:
		return fmt.Errorf("saving an export: %w", err)
	case changed > 0:
		return nil
	}
	// MySQL counts a row that was given what it had as unchanged.
	found, err := exports().WhereEq("id", e.ID).Count(ctx)
	switch {
	case err != nil:
		return fmt.Errorf("saving an export: %w", err)
	case found == 0:
		return &db.NotFoundError{Table: exportsTable}
	}

	return nil
}

// RemoveExport forgets an export. Its file is the caller's to delete.
func RemoveExport(ctx context.Context, id int64) error {
	if _, err := exports().WhereEq("id", id).Delete(ctx); err != nil {
		return fmt.Errorf("deleting an export: %w", err)
	}

	return nil
}

// ExpiredExports are those whose time was up at that moment, up to limit.
func ExpiredExports(ctx context.Context, at time.Time, limit int) ([]Export, error) {
	found, err := exports().Where("expires_at", "<=", at).OrderBy("expires_at").Limit(limit).Get[Export](ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the expired exports: %w", err)
	}

	return found, nil
}
