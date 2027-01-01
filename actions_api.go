package wheelhouse

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// The longest key a selection may send.
const longestKey = 255

// may reads a check as yes or no. Anything but a refusal is an error.
func may(err error) (bool, error) {
	var denial *auth.Denial
	if errors.As(err, &denial) {
		return false, nil
	}

	return err == nil, err
}

func action(r *web.Request, a screens.Action) api.Action {
	return api.Action{
		Name: a.Name, Label: translated(r, a.Label), Icon: a.Icon, Confirm: translated(r, a.Confirm),
		Danger: a.Danger, Form: a.Form != nil, Bulk: !a.Single && !a.Page,
	}
}

// recordActions are offered to whoever sees the list; each record decides.
func recordActions(r *web.Request, s *screens.Screen) []api.Action {
	out := []api.Action{}
	for _, a := range s.Actions {
		if !a.Page {
			out = append(out, action(r, a))
		}
	}

	return out
}

func pageActions(r *web.Request, s *screens.Screen) ([]api.Action, error) {
	allowed, err := s.PageActions(r)
	if err != nil {
		return nil, err
	}
	out := []api.Action{}
	for _, a := range allowed {
		out = append(out, action(r, a))
	}

	return out, nil
}

// named is the resource and its action that the request names, of the kind
// asked for.
func (p *Panel[U]) named(r *web.Request, kind func(screens.Action) bool) (*screens.Screen, screens.Action, *web.Response) {
	s, refused := p.screen(r)
	if refused != nil {
		return nil, screens.Action{}, refused
	}
	a, ok := s.Action(r.PathValue("action"))
	if !ok || !kind(a) {
		return nil, screens.Action{}, web.Abort(http.StatusNotFound)
	}

	return s, a, nil
}

func anyKind(screens.Action) bool     { return true }
func onRecords(a screens.Action) bool { return !a.Page }
func onPages(a screens.Action) bool   { return a.Page }

// asking is named, for reading what the action asks for. A page action's is
// only for those who may run it.
func (p *Panel[U]) asking(r *web.Request) (*screens.Screen, screens.Action, *web.Response) {
	s, a, refused := p.named(r, anyKind)
	if refused == nil && a.Page {
		if err := s.MayRunPage(r, a); err != nil {
			refused = web.Fail(err)
		}
	}

	return s, a, refused
}

func (p *Panel[U]) actionForm(r *web.Request) *web.Response {
	s, a, refused := p.asking(r)
	if refused != nil {
		return refused
	}

	return web.JSON(described(r, s, a.Form, false))
}

func (p *Panel[U]) actionOptions(r *web.Request) *web.Response {
	s, a, refused := p.asking(r)
	if refused != nil {
		return refused
	}
	search, invalid := searched(r)
	if invalid != nil {
		return invalid
	}
	options, more, err := s.ActionOptions(r, a, r.PathValue("field"), search)
	if err != nil {
		return web.Fail(err)
	}

	return picked(options, more)
}

func (p *Panel[U]) runAction(r *web.Request) *web.Response {
	s, a, refused := p.named(r, onRecords)
	if refused != nil {
		return refused
	}

	return ran(r)(s.Run(r, a, r.PathValue("key")))
}

func (p *Panel[U]) startAction(r *web.Request) *web.Response {
	s, a, refused := p.named(r, onPages)
	if refused != nil {
		return refused
	}

	return ran(r)(s.RunPage(r, a))
}

func ran(r *web.Request) func(screens.Outcome, error) *web.Response {
	return func(out screens.Outcome, err error) *web.Response {
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(api.ActionResult{Message: translated(r, out.Message), To: out.To})
	}
}

func (p *Panel[U]) runSelection(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	// The panel's own sit where an action would; no action may have their names.
	name := r.PathValue("action")
	own := map[string]func(context.Context, screens.Selection) (screens.Report, error){"delete": s.DeleteBulk}
	if s.Trash {
		own["restore"], own["force-delete"] = s.RestoreBulk, s.ForceDeleteBulk
	}
	a, ok := s.Action(name)
	if own[name] == nil && (!ok || a.Page) {
		return web.Abort(http.StatusNotFound)
	}
	sel, invalid := selection(r)
	if invalid != nil {
		return invalid
	}

	var report screens.Report
	var err error
	if run := own[name]; run != nil {
		report, err = run(r, sel)
	} else {
		report, err = s.RunBulk(r, a, sel)
	}
	if err != nil {
		return unrun(r, err)
	}

	out := api.BulkResult{
		Done: report.Done, NotApplicable: report.NotApplicable, Gone: report.Gone, Handled: report.Handled,
		Failures: []api.BulkFailure{}, Rest: report.Rest, Next: report.Next, Stopped: report.Stopped,
	}
	for _, f := range report.Failures {
		out.Failures = append(out.Failures, api.BulkFailure{Key: f.Key, Title: f.Title, Message: translated(r, f.Message)})
	}

	return web.JSON(out)
}

// unrun is the answer to a run over many records that didn't happen.
func unrun(r *web.Request, err error) *web.Response {
	var recounted *screens.Recounted
	if errors.As(err, &recounted) {
		return web.JSON(api.Recounted{
			Message: lang.Get(r, "The number of matching records changed. Check it and try again."), Count: recounted.Count,
		}).WithStatus(recounted.StatusCode())
	}

	return web.Fail(err)
}

// selection is what the request asks to act on, within what a request may hold.
func selection(r *web.Request) (screens.Selection, *web.Response) {
	sent, err := r.JSON[api.Selection]()
	if err != nil {
		return screens.Selection{}, web.Fail(err)
	}
	long := func(key string) bool { return utf8.RuneCountInString(key) > longestKey }
	if slices.ContainsFunc(sent.Keys, long) {
		return screens.Selection{}, web.Invalid("_keys", lang.Get(r, "Reload the page and try again."))
	}
	sel := screens.Selection{Keys: sent.Keys}
	m := sent.Matching
	switch {
	case m == nil:
		return sel, nil
	case utf8.RuneCountInString(m.Search) > longestSearch:
		return screens.Selection{}, web.Invalid("search", lang.Get(r, "Search for :max characters or fewer.", "max", longestSearch))
	case len(m.Filter) > screens.MostFilterValues:
		return screens.Selection{}, web.Invalid("filter", lang.Get(r, "Choose :max filter values or fewer.", "max", screens.MostFilterValues))
	case tooLong(r, m.Where) != nil:
		return screens.Selection{}, tooLong(r, m.Where)
	case long(m.After):
		return screens.Selection{}, web.Invalid("after", lang.Get(r, "Reload the page and try again."))
	}
	sel.Matching = &screens.Matching{
		Request: screens.Request{Tab: m.Tab, Search: m.Search, Filters: m.Filter, Where: m.Where},
		Count:   m.Count, Left: m.Left, After: m.After,
	}

	return sel, nil
}
