package screens

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Outcome is what an action that succeeded answers with.
type Outcome struct{ Message, To string }

var errDoesNotApply = errors.New("wheelhouse: the action doesn't apply to the record")

type inapplicable struct{ message string }

func (i inapplicable) Error() string { return i.message }

// StatusCode is 422 Unprocessable Content.
func (inapplicable) StatusCode() int { return http.StatusUnprocessableEntity }

func (inapplicable) Is(target error) bool { return target == errDoesNotApply }

// may asks whether the user may run the action, on a record or, with nil, for
// a page.
func (s *Screen) may(ctx context.Context, a Action, record any) error {
	switch {
	case a.Can != nil:
		return a.Can(ctx, record)
	case s.Policy != nil:
		return auth.Deny("This action is unauthorized.")
	default:
		return s.open()
	}
}

// OfferedActions are the actions the user may run on the record now.
func (s *Screen) OfferedActions(ctx context.Context, record any) ([]string, error) {
	offered := []string{}
	for _, a := range s.Actions {
		if a.Page || a.Applies != nil && !a.Applies(record) {
			continue
		}
		may, err := allowed(s.may(ctx, a, record))
		if err != nil {
			return nil, err
		}
		if may {
			offered = append(offered, a.Name)
		}
	}

	return offered, nil
}

// MayRunPage asks whether the user may run a page action.
func (s *Screen) MayRunPage(ctx context.Context, a Action) error {
	return s.may(ctx, a, nil)
}

// PageActions are the page actions the user may run.
func (s *Screen) PageActions(ctx context.Context) ([]Action, error) {
	var out []Action
	for _, a := range s.Actions {
		if !a.Page {
			continue
		}
		may, err := allowed(s.may(ctx, a, nil))
		if err != nil {
			return nil, err
		}
		if may {
			out = append(out, a)
		}
	}

	return out, nil
}

// runnable asks what View and the action say about the record, which the
// caller read within the user's scope.
func (s *Screen) runnable(ctx context.Context, a Action, record any) error {
	if err := s.MayView(ctx, record); err != nil {
		return err
	}

	return s.stillRunnable(ctx, a, record)
}

func (s *Screen) stillRunnable(ctx context.Context, a Action, record any) error {
	if err := s.may(ctx, a, record); err != nil {
		return err
	}
	if a.Applies != nil && !a.Applies(record) {
		return inapplicable{lang.Get(ctx, "This no longer applies to the record.")}
	}

	return nil
}

// Run runs a record's action with the request's inputs.
func (s *Screen) Run(r *web.Request, a Action, key string) (Outcome, error) {
	record, err := s.Source.Find(r, s.Visible(r), key, false)
	if err != nil {
		return Outcome{}, err
	}
	// Before the inputs, so that someone refused learns nothing from the form.
	if err := s.runnable(r, a, record); err != nil {
		return Outcome{}, err
	}
	values, err := a.inputs(r, s)
	if err != nil {
		return Outcome{}, err
	}
	_, out, err := s.act(r, a, key, values, nil)

	return out, err
}

// RunPage runs a page action with the request's inputs. It opens no
// transaction: the action's function decides.
func (s *Screen) RunPage(r *web.Request, a Action) (Outcome, error) {
	if err := s.may(r, a, nil); err != nil {
		return Outcome{}, err
	}
	values, err := a.inputs(r, s)
	if err != nil {
		return Outcome{}, err
	}
	message, to, err := a.Run(r, nil, values)
	// Without a transaction, one that failed may have written something.
	s.Source.Changed(r)
	if err != nil {
		return Outcome{}, unable(r, err)
	}

	return s.outcome(r, a, message, to)
}

// act runs the action on one record, locked and checked again, in one
// transaction that last ends. The title is set for a record the user may view.
func (s *Screen) act(ctx context.Context, a Action, key string, values map[string]any, last func(context.Context) error) (title string, out Outcome, err error) {
	err = db.TransactionWithAttempts(ctx, writeAttempts, func(ctx context.Context) error {
		record, err := s.Source.Find(ctx, s.Visible(ctx), key, true)
		if err != nil {
			return err
		}
		if err := s.MayView(ctx, record); err != nil {
			return err
		}
		title = s.titleOf(record)
		if err := s.stillRunnable(ctx, a, record); err != nil {
			return err
		}
		message, to, err := a.Run(ctx, record, maps.Clone(values))
		if err != nil {
			return err
		}
		s.Source.Changed(ctx)
		if out, err = s.outcome(ctx, a, message, to); err != nil {
			return err
		}

		return after(ctx, last)
	})
	if err != nil {
		return title, Outcome{}, unable(ctx, err)
	}

	return title, out, nil
}

// after runs last at the end of a record's transaction, if there is one.
func after(ctx context.Context, last func(context.Context) error) error {
	if last == nil {
		return nil
	}

	return last(ctx)
}

// unable says why an action failed, in the panel's words where it has them.
func unable(ctx context.Context, err error) error {
	var refused spec.Refusal
	switch {
	case errors.As(err, &refused):
		return &Refused{Message: lang.Get(ctx, string(refused))}
	// An action may delete or repoint, so a write's wording could be untrue.
	case db.FailureOf(err) == db.ForeignKeyViolation:
		return &Refused{Message: lang.Get(ctx, "This would break a link between records, so the database refused it.")}
	}

	return refusal(ctx, err, false, nil)
}

func (s *Screen) titleOf(record any) string {
	value := reflect.ValueOf(record).Elem()
	if title := Text(value, s.Model.Title()); title != "" {
		return title
	}

	return keyOf(value, s.Model.Key)
}

func (s *Screen) outcome(ctx context.Context, a Action, message, to string) (Outcome, error) {
	if message == "" {
		message = lang.Get(ctx, ":action: done.", "action", lang.Get(ctx, a.Label))
	}
	if to != "" && !s.leadsHere(to) {
		return Outcome{}, fmt.Errorf("wheelhouse: %s's action %q answered with To %q: give a page of the panel, such as %q, or a path on this site that starts with /",
			s.Slug, a.Name, to, s.Slug+"/12")
	}

	return Outcome{Message: message, To: to}, nil
}

// leadsHere reports whether to is a page of the panel or a path on this site.
func (s *Screen) leadsHere(to string) bool {
	if strings.ContainsFunc(to, unicode.IsControl) || strings.Contains(to, `\`) {
		return false
	}
	if strings.HasPrefix(to, "/") {
		u, err := url.Parse(to)

		return err == nil && !strings.HasPrefix(to, "//") && u.Scheme == "" && u.Host == ""
	}
	slug, key, keyed := strings.Cut(to, "/")
	if !slices.Contains(s.pages, slug) {
		return false
	}

	// A record's form is a page of its own.
	if record, form := strings.CutSuffix(key, "/edit"); form {
		key = record
	}

	return !keyed || key != "" && key != "." && key != ".." && !strings.Contains(key, "/")
}

// inputs validates what the request gave and returns every field by name, as
// its type, empty ones included. It answers a live check before anything runs.
func (a Action) inputs(r *web.Request, s *Screen) (map[string]any, error) {
	if a.Form == nil {
		if r.IsPrecognitive() {
			// With nothing to check, only this stops the action from running.
			return nil, r.ValidateInto(&struct{}{})
		}

		return map[string]any{}, nil
	}
	input, err := r.JSON[map[string]any]()
	if err != nil {
		return nil, err
	}
	hidden := a.Form.hidden(input, submission{creating: true})
	valid, err := a.Form.create.Validate(r, hidden...)
	if err != nil {
		return nil, err
	}

	values := make(map[string]any, len(a.Form.Fields))
	for _, f := range a.Form.Fields {
		given, ok := valid[f.Name]
		if !ok {
			given = reflect.Zero(reflect.PointerTo(inputType(f))).Interface()
		}
		if at, ok := given.(*time.Time); ok && at != nil {
			utc := at.UTC()
			given = &utc
		}
		values[f.Name] = given
	}

	return values, nil
}
