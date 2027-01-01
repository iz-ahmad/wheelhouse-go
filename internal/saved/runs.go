package saved

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// RunState is how far a run over many records has got.
type RunState string

// The states a run goes through.
const (
	RunWaiting RunState = "waiting"
	RunRunning RunState = "running"
	RunDone    RunState = "done"
	RunStopped RunState = "stopped"
	RunFailed  RunState = "failed"
)

// How long a run that hasn't ended is kept. Ending it gives it its own time.
const unended = 30 * 24 * time.Hour

var open = []string{string(RunWaiting), string(RunRunning)}

// ErrMoved says that a run is no longer as the caller read it: it has gone on,
// ended or been removed, or it hasn't ended yet.
var ErrMoved = errors.New("saved: the run is no longer where it was")

// Refusal is a record a run could not do, and why.
type Refusal struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// Run is an action or a delete over many records that a job works through, one
// record at a time.
type Run struct {
	ID       int64
	User     string `db:"user_id"`
	Resource string
	Action   string
	Locale   string
	// Asked is which records, and Input what the form asked, both as JSON.
	// Input is erased once the run ends.
	Asked, Input string
	State        RunState
	// Total is how many records were confirmed, and Handled how many the run
	// has been through. The five after it say what became of those.
	Total, Handled, Done, NotApplicable, Gone, Refused, Failed int
	// LastKey is the key of the last record handled.
	LastKey string
	// Refusals are some of the records refused or failed, as JSON.
	Refusals string
	// Problem is why it stopped or failed, for its owner to read.
	Problem                         string
	ExpiresAt, CreatedAt, UpdatedAt time.Time
}

func runs() *db.Query { return db.Table(runsTable).WhereEq("panel", panel) }

// listed are the user's that haven't ended or haven't expired.
func listed(ctx context.Context, user string) *db.Query {
	return runs().WhereEq("user_id", user).WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereIn("state", open).OrWhere("expires_at", ">", date.Now(ctx))
	})
}

// Runs are the user's, newest first, without the expired ones, and without what
// was asked for and entered, which are large and not shown.
func Runs(ctx context.Context, user string) ([]Run, error) {
	found, err := listed(ctx, user).OrderByDesc("id").Limit(MostExports).Select(
		"id", "resource", "action", "state", "problem", "total", "handled", "done", "not_applicable",
		"gone", "refused", "failed", "refusals", "created_at", "updated_at",
	).Get[Run](ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the runs: %w", err)
	}

	return found, nil
}

// HasRuns says whether Runs would find any.
func HasRuns(ctx context.Context, user string) (bool, error) {
	found, err := listed(ctx, user).Count(ctx)
	if err != nil {
		return false, fmt.Errorf("counting the runs: %w", err)
	}

	return found > 0, nil
}

// RunOf is one of the user's. Another's is not found.
func RunOf(ctx context.Context, user string, id int64) (Run, error) {
	r, err := runs().WhereEq("user_id", user).WhereEq("id", id).First[Run](ctx)
	if err != nil {
		return Run{}, fmt.Errorf("reading a run: %w", err)
	}

	return r, nil
}

// AnyRun is a run, whoever owns it: the job's.
func AnyRun(ctx context.Context, id int64) (Run, error) {
	r, err := runs().WhereEq("id", id).First[Run](ctx)
	if err != nil {
		return Run{}, fmt.Errorf("reading a run: %w", err)
	}

	return r, nil
}

// AddRun keeps a new run of the user's, or returns ErrTooMany. The limits are
// those of exports.
func AddRun(ctx context.Context, user string, r Run) (Run, error) {
	now := date.Now(ctx)
	r.User, r.CreatedAt, r.UpdatedAt, r.ExpiresAt = user, now, now, now.Add(unended)
	id, err := db.Table(runsTable).InsertGetID(ctx, db.Values{
		"panel": panel, "user_id": user, "resource": r.Resource, "action": r.Action, "locale": r.Locale,
		"asked": r.Asked, "input": r.Input, "state": string(r.State), "total": r.Total, "handled": r.Handled,
		"done": r.Done, "not_applicable": r.NotApplicable, "gone": r.Gone, "refused": r.Refused, "failed": r.Failed,
		"last_key": r.LastKey, "refusals": r.Refusals, "problem": r.Problem, "expires_at": r.ExpiresAt,
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return Run{}, fmt.Errorf("saving a run: %w", err)
	}
	r.ID = id

	// Counted after the insert, so that requests sent together can't all find room.
	unfinished, err := listed(ctx, user).Where("id", "<=", id).WhereIn("state", open).Count(ctx)
	if err != nil {
		return Run{}, fmt.Errorf("counting the runs: %w", err)
	}
	kept, err := listed(ctx, user).Where("id", "<=", id).Count(ctx)
	if err != nil {
		return Run{}, fmt.Errorf("counting the runs: %w", err)
	}
	if unfinished > MostUnfinished || kept > MostExports {
		if _, err := runs().WhereEq("id", id).Delete(ctx); err != nil {
			return Run{}, fmt.Errorf("deleting a run: %w", err)
		}

		return Run{}, ErrTooMany
	}

	return r, nil
}

// BeginRun marks a waiting run as running. It is false for one that has ended
// or is gone.
func BeginRun(ctx context.Context, id int64) (bool, error) {
	changed, err := runs().WhereEq("id", id).WhereEq("state", string(RunWaiting)).
		Update(ctx, db.Values{"state": string(RunRunning), "updated_at": date.Now(ctx)})
	if err != nil {
		return false, fmt.Errorf("starting a run: %w", err)
	}
	if changed > 0 {
		return true, nil
	}
	found, err := runs().WhereEq("id", id).WhereEq("state", string(RunRunning)).Count(ctx)
	if err != nil {
		return false, fmt.Errorf("starting a run: %w", err)
	}

	return found > 0, nil
}

// AdvanceRun saves where a run has got to, only if it is still running with
// from records handled. Anything else is ErrMoved, so that inside a record's
// transaction a stopped run, or another worker's, takes the record back.
func AdvanceRun(ctx context.Context, r Run, from int) error {
	changed, err := runs().WhereEq("id", r.ID).WhereEq("state", string(RunRunning)).WhereEq("handled", from).
		Update(ctx, db.Values{
			"handled": r.Handled, "done": r.Done, "not_applicable": r.NotApplicable, "gone": r.Gone,
			"refused": r.Refused, "failed": r.Failed, "last_key": r.LastKey, "refusals": r.Refusals,
			"updated_at": date.Now(ctx),
		})
	switch {
	case err != nil:
		return fmt.Errorf("saving a run: %w", err)
	case changed == 0:
		return ErrMoved
	}

	return nil
}

// EndRun ends a run that hasn't, erases what its form asked, and keeps it until
// expires. It is false for one that had ended or is gone.
func EndRun(ctx context.Context, id int64, state RunState, problem string, expires time.Time) (bool, error) {
	changed, err := runs().WhereEq("id", id).WhereIn("state", open).Update(ctx, db.Values{
		"state": string(state), "problem": problem, "input": "", "expires_at": expires, "updated_at": date.Now(ctx),
	})
	if err != nil {
		return false, fmt.Errorf("ending a run: %w", err)
	}

	return changed > 0, nil
}

// RemoveRun forgets one of the user's that has ended. One that hasn't is
// ErrMoved.
func RemoveRun(ctx context.Context, user string, id int64) error {
	removed, err := runs().WhereEq("user_id", user).WhereEq("id", id).WhereNotIn("state", open).Delete(ctx)
	switch {
	case err != nil:
		return fmt.Errorf("deleting a run: %w", err)
	case removed > 0:
		return nil
	}
	if _, err := RunOf(ctx, user, id); err != nil {
		return err
	}

	return ErrMoved
}

// ClearRuns forgets ended runs whose time was up at that moment, up to limit.
func ClearRuns(ctx context.Context, at time.Time, limit int) error {
	// Not every database limits a delete, so they are found first.
	found, err := runs().WhereNotIn("state", open).Where("expires_at", "<=", at).
		OrderBy("expires_at").Limit(limit).Get[Run](ctx)
	switch {
	case err != nil:
		return fmt.Errorf("reading the expired runs: %w", err)
	case len(found) == 0:
		return nil
	}
	ids := make([]int64, len(found))
	for i, r := range found {
		ids[i] = r.ID
	}
	if _, err := runs().WhereIn("id", ids).Delete(ctx); err != nil {
		return fmt.Errorf("deleting the expired runs: %w", err)
	}

	return nil
}
