package screens

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// What one request and one run may cost.
const (
	// MostSelected is how many records a selection holds.
	MostSelected = 100
	mostMatching = records.MostCounted
	// No record is started past this, so that no proxy cuts the request off.
	partTime = 5 * time.Second
)

// Matching asks for every record a list shows.
type Matching struct {
	Request
	// Count is how many there were when the person confirmed, and Left how
	// many of those are still to do.
	Count, Left int
	// After is the last key handled, or empty at the start.
	After string
}

// Selection is the records to act on: some keys, or all that match.
type Selection struct {
	Keys     []string
	Matching *Matching
}

// Failure is one record that refused. Title is empty for one the user may not
// view.
type Failure struct{ Key, Title, Message string }

// Report is what one part of a run did.
type Report struct {
	Done, NotApplicable, Gone int
	Failures                  []Failure
	// Next resumes a run over all that match after this key.
	Next string
	// Handled is how many records this part dealt with.
	Handled int
	// Rest are the keys sent that weren't reached in time.
	Rest []string
	// Stopped says an unexpected error ended the run.
	Stopped bool
}

// Recounted says the list no longer matches what was confirmed.
type Recounted struct{ Count int }

func (r *Recounted) Error() string {
	return fmt.Sprintf("wheelhouse: %d records match now", r.Count)
}

// StatusCode is 409 Conflict.
func (*Recounted) StatusCode() int { return http.StatusConflict }

// RunBulk runs a record's action on each selected record, each in its own
// transaction. The inputs are checked once, before the first.
func (s *Screen) RunBulk(r *web.Request, a Action, sel Selection) (Report, error) {
	if a.Single || a.Page {
		return Report{}, &Refused{Message: lang.Get(r, "This action runs on one record at a time.")}
	}
	values, err := a.inputs(r, s)
	if err != nil {
		return Report{}, err
	}

	return s.over(r, a.Name, sel, false, func(ctx context.Context, key string) (string, error) {
		title, _, err := s.act(ctx, a, key, values, nil)

		return title, err
	})
}

// DeleteBulk deletes each selected record the user may delete.
func (s *Screen) DeleteBulk(ctx context.Context, sel Selection) (Report, error) {
	if s.NoBulkDelete {
		return Report{}, &db.NotFoundError{Table: s.Model.Table}
	}

	return s.over(ctx, "delete", sel, false, alone(s.delete))
}

// alone is a record's delete, restore or force delete with nothing to finish
// its transaction.
func alone(do func(context.Context, string, func(context.Context) error) (string, error)) func(context.Context, string) (string, error) {
	return func(ctx context.Context, key string) (string, error) { return do(ctx, key, nil) }
}

// over runs each on the selected records until the time for a request is up.
// trashed says they are records in the trash.
func (s *Screen) over(ctx context.Context, name string, sel Selection, trashed bool, each func(context.Context, string) (string, error)) (Report, error) {
	keys, more, err := s.selected(ctx, sel, trashed)
	if err != nil {
		return Report{}, err
	}

	report := Report{Failures: []Failure{}, Rest: []string{}}
	for start := date.Now(ctx); report.Handled < len(keys); report.Handled++ {
		if report.Handled > 0 && (ctx.Err() != nil || date.Now(ctx).Sub(start) >= partTime) {
			break
		}
		key := keys[report.Handled]
		title, err := each(ctx, key)
		if err != nil && ctx.Err() != nil {
			break
		}
		if !report.Add(key, title, err) {
			// As a 500: the framework leaves a 404 unreported, and here it is a fault.
			laravel.Report(ctx, &web.Error{Status: http.StatusInternalServerError,
				Err: fmt.Errorf("wheelhouse: %s's action %q on %s: %w", s.Slug, name, key, err)})
			report.Stopped = true

			return report, nil
		}
	}

	left := keys[report.Handled:]
	switch {
	case sel.Matching == nil:
		report.Rest = append(report.Rest, left...)
	case report.Handled > 0 && (len(left) > 0 || more):
		report.Next = keys[report.Handled-1]
	}

	return report, nil
}

// Add counts what became of one record. It is false for an error nobody meant
// the person to read.
func (r *Report) Add(key, title string, err error) bool {
	var said interface {
		error
		StatusCode() int
	}
	var denied *auth.Denial
	switch {
	case err == nil:
		r.Done++
	case errors.Is(err, errDoesNotApply):
		r.NotApplicable++
	case !errors.As(err, &said) || said.StatusCode() < 400 || said.StatusCode() >= 500:
		return false
	case said.StatusCode() == http.StatusNotFound && title == "":
		r.Gone++
	// An ability may hide its refusal: that is about this record alone.
	case said.StatusCode() == http.StatusNotFound && errors.As(err, &denied):
		r.Failures = append(r.Failures, Failure{Key: key, Title: title, Message: "This action is unauthorized."})
	// Not found after the record was: the action's own reading failed.
	case said.StatusCode() == http.StatusNotFound:
		return false
	default:
		r.Failures = append(r.Failures, Failure{Key: key, Title: title, Message: said.Error()})
	}

	return true
}

// selected are the keys of this part, and whether more of a run over all that
// match may follow them.
func (s *Screen) selected(ctx context.Context, sel Selection, trashed bool) ([]string, bool, error) {
	switch {
	case (sel.Matching == nil) == (len(sel.Keys) == 0):
		return nil, false, reload(ctx)
	case sel.Matching != nil:
		return s.matched(ctx, *sel.Matching, trashed)
	case len(sel.Keys) > MostSelected:
		return nil, false, &Refused{Message: lang.Get(ctx, "Select at most 100 records at a time.")}
	}

	var keys []string
	seen := map[string]bool{}
	for _, key := range sel.Keys {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}

	return keys, false, nil
}

func reload(ctx context.Context) error {
	return &Refused{Message: lang.Get(ctx, "Reload the page and try again.")}
}

func (s *Screen) matched(ctx context.Context, m Matching, trashed bool) ([]string, bool, error) {
	var after any
	if m.After != "" {
		key, ok := parseKey(s.Model, s.Model.Key, m.After)
		if !ok {
			return nil, false, reload(ctx)
		}
		after = key
	}
	query, err := s.confirmed(ctx, m, trashed, mostMatching)
	if err != nil {
		return nil, false, err
	}
	if after == nil {
		if err := s.recount(ctx, m.Tab, query, m.Count, mostMatching); err != nil {
			return nil, false, err
		}
	}
	left := max(0, min(m.Left, m.Count))
	limit := min(MostSelected, left)
	if limit == 0 {
		return nil, false, nil
	}
	page, err := s.from(m.Tab).Keys(ctx, query, after, limit)
	if err != nil {
		return nil, false, searchDown(ctx, err)
	}
	keys := make([]string, len(page))
	for i, record := range page {
		keys[i] = keyOf(reflect.ValueOf(record).Elem(), s.Model.Key)
	}

	return keys, len(keys) == limit && left > limit, nil
}

// confirmed is the query of a run over all that match, refused when the list
// can't be read as the person saw it or more than most were confirmed.
func (s *Screen) confirmed(ctx context.Context, m Matching, trashed bool, most int) (records.Query, error) {
	switch {
	// What matches in the trash is only restored or deleted for good, and
	// those run nowhere else.
	case s.inTrash(m.Tab) != trashed:
		return records.Query{}, reload(ctx)
	case m.Count > most:
		return records.Query{}, narrowFirst(ctx, most)
	case m.Count < 1, !s.hasTab(m.Tab):
		return records.Query{}, reload(ctx)
	}
	query, _, applied, _, err := s.matches(ctx, m.Request)
	if err != nil {
		return records.Query{}, err
	}
	// A list ignores a filter it can't read. Here that would widen the run.
	for _, sent := range m.Filters {
		name, value, _ := strings.Cut(sent, ":")
		if value == "" || !slices.ContainsFunc(applied, func(a Applied) bool { return a.Name == name }) {
			return records.Query{}, reload(ctx)
		}
	}

	return query, nil
}

// recount refuses a list that no longer holds the number confirmed.
func (s *Screen) recount(ctx context.Context, tab string, query records.Query, confirmed, most int) error {
	query.Most = most
	count, err := s.from(tab).Matching(ctx, query)
	switch {
	case err != nil:
		return searchDown(ctx, err)
	case count.More:
		return narrowFirst(ctx, most)
	case count.N != confirmed:
		return &Recounted{Count: count.N}
	}

	return nil
}

func narrowFirst(ctx context.Context, most int) error {
	if most > mostMatching {
		return &Refused{Message: lang.Get(ctx, "Narrow the list first: at most 100,000 records at once.")}
	}

	return &Refused{Message: lang.Get(ctx, "Narrow the list first: at most 10,000 records at once.")}
}

func searchDown(ctx context.Context, err error) error {
	if !errors.Is(err, records.ErrSearchDown) {
		return err
	}

	return web.Errorf(http.StatusServiceUnavailable, "%s", lang.Get(ctx, "The search service isn't answering, so every match can't be selected. Try again, or pick records one by one."))
}
