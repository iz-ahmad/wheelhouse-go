package wheelhouse

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// How long a run may stay as it is before the page says so.
const (
	slowToStart = time.Minute
	slowToMove  = 2 * time.Minute
)

// mostMatching is the most records a run over all that match may take.
func (p *Panel[U]) mostMatching() int {
	if p.queued {
		return screens.MostQueued
	}

	return records.MostCounted
}

func (p *Panel[U]) queueSelection(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	name := r.PathValue("action")
	if !p.queued || !s.Queueable(name) {
		return web.Abort(http.StatusNotFound)
	}
	sel, invalid := selection(r)
	if invalid != nil {
		return invalid
	}
	// Fewer records are done while the user waits.
	if sel.Matching == nil || len(sel.Keys) > 0 || sel.Matching.Count <= records.MostCounted {
		return web.Invalid("_matching", lang.Get(r, "Run this from the list."))
	}

	asked, input, err := s.Ask(r, name, *sel.Matching)
	if err != nil {
		return unrun(r, err)
	}
	kept, err := p.runs.Start(r, userID[U](r), s, name, sel.Matching.Count, asked, input)
	switch {
	case errors.Is(err, saved.ErrTooMany):
		return web.Invalid("_matching", lang.Get(r, "You have too many background tasks. Wait for one to finish, or remove one on the Background tasks page."))
	case err != nil:
		return web.Fail(err)
	}
	out, err := p.apiRun(r, kept)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(out).WithStatus(http.StatusAccepted)
}

func (p *Panel[U]) listRuns(r *web.Request) *web.Response {
	found, err := saved.Runs(r, userID[U](r))
	if err != nil {
		return web.Fail(err)
	}
	out := api.Runs{Runs: []api.Run{}}
	for _, run := range found {
		one, err := p.apiRun(r, run)
		if err != nil {
			return web.Fail(err)
		}
		out.Runs = append(out.Runs, one)
	}

	return web.JSON(out)
}

func (p *Panel[U]) apiRun(r *web.Request, run saved.Run) (api.Run, error) {
	out := api.Run{
		ID: run.ID, Resource: run.Resource, Label: run.Resource, Action: run.Action,
		ActionLabel: actionLabel(r, nil, run.Action), State: string(run.State), Problem: run.Problem,
		Total: run.Total, Handled: run.Handled, Done: run.Done, NotApplicable: run.NotApplicable,
		Gone: run.Gone, Refused: run.Refused, Failed: run.Failed, Refusals: []api.BulkFailure{},
		CreatedAt: run.CreatedAt.UTC().Format(time.RFC3339),
		Slow: run.State == saved.RunWaiting && date.Now(r).Sub(run.CreatedAt) > slowToStart ||
			run.State == saved.RunRunning && date.Now(r).Sub(run.UpdatedAt) > slowToMove,
	}
	s, ok := p.screenOf(run.Resource)
	if !ok {
		return out, nil
	}
	out.Label, out.ActionLabel = translated(r, s.Label), actionLabel(r, s, run.Action)
	// The report names records, which the right to see may have left since.
	open, err := may(s.MayViewAny(r))
	if err != nil || !open || run.Refusals == "" {
		return out, err
	}
	var refusals []saved.Refusal
	if err := json.Unmarshal([]byte(run.Refusals), &refusals); err != nil {
		return out, fmt.Errorf("wheelhouse: reading a run's report: %w", err)
	}
	for _, f := range refusals {
		out.Refusals = append(out.Refusals, api.BulkFailure{Key: f.Key, Title: f.Title, Message: translated(r, f.Message)})
	}

	return out, nil
}

// actionLabel is what the run's action is called: the application's own, or one
// of the panel's.
func actionLabel(r *web.Request, s *screens.Screen, name string) string {
	switch name {
	case "delete":
		return lang.Get(r, "Delete")
	case "restore":
		return lang.Get(r, "Restore")
	case "force-delete":
		return lang.Get(r, "Delete for good")
	}
	if s != nil {
		if a, ok := s.Action(name); ok {
			return translated(r, a.Label)
		}
	}

	return name
}

// An id that is no number is nobody's run.
func runID(r *web.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("run"), 10, 64)

	return id
}

func (p *Panel[U]) stopRun(r *web.Request) *web.Response {
	if err := p.runs.Stop(r, userID[U](r), runID(r)); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) removeRun(r *web.Request) *web.Response {
	err := saved.RemoveRun(r, userID[U](r), runID(r))
	switch {
	case errors.Is(err, saved.ErrMoved):
		return web.Fail(web.Errorf(http.StatusConflict, "%s", lang.Get(r, "Stop it first, or wait for it to finish.")))
	case err != nil:
		return web.Fail(err)
	}

	return web.NoContent()
}

// hasTasks says there is work in the background to show: with queued exports,
// or while the user has a run or a file from one.
func (p *Panel[U]) hasTasks(r *web.Request) bool {
	if p.cfg.Exports.Queue {
		return true
	}
	// The menu works without the link, so a failure is only reported.
	found, err := saved.Runs(r, userID[U](r))
	if err != nil {
		laravel.Report(r, fmt.Errorf("wheelhouse: looking for runs: %w", err))
	}
	if len(found) > 0 {
		return true
	}
	files, err := saved.Exports(r, userID[U](r))
	if err != nil {
		laravel.Report(r, fmt.Errorf("wheelhouse: looking for exports: %w", err))
	}

	return len(files) > 0
}
