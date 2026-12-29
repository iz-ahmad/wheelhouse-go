package wheelhousetest

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/runs"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// The built-in delete takes a selection as an action does.
const deletion = "delete"

// The most records one request takes.
const mostSelected = 100

// Act runs an action on a record, as its button does.
func (r *Resource) Act(name string, key any, values Values) *webtest.Response {
	p := r.panel
	p.t.Helper()
	r.known(name, r.actions().Records, "on a record")
	at := r.route("runAction", "key", p.key(key), "action", name)

	return p.client.PostJSON(at, r.sent(name, values))
}

// Start runs a page action, one that works on no record.
func (r *Resource) Start(name string, values Values) *webtest.Response {
	p := r.panel
	p.t.Helper()
	r.known(name, r.actions().Pages, "that runs on no record")

	return p.client.PostJSON(r.route("startAction", "action", name), r.sent(name, values))
}

// AssertActions fails unless these, and no others, are the actions the user may
// run on the record now.
func (r *Resource) AssertActions(key any, names ...string) *Resource {
	p := r.panel
	p.t.Helper()
	for _, name := range names {
		r.known(name, r.actions().Records, "on a record")
	}
	text := p.key(key)
	res := r.Record(key)
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: %s record %s can't be read: status %d", p.who, r.slug, text, res.Status)
	}
	got := decode[struct {
		Actions []string `json:"actions"`
	}](p, res).Actions
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(names))) {
		p.t.Errorf("%s: %s record %s offers %v, not %v", p.who, r.slug, text, got, names)
	}

	return r
}

// Outcome is what an action did on many records.
type Outcome struct {
	panel         *Panel
	what          string
	done, skipped int
	refused       []string
	// Refusals a queued run counted and didn't list.
	unlisted int
}

// ActOn runs an action, or "delete", on the records, as selecting them does.
func (r *Resource) ActOn(name string, keys []any, values Values) *Outcome {
	p := r.panel
	p.t.Helper()
	out, inputs := r.selecting(name, values)
	// Nothing sent would prove nothing, such as that the user may not.
	if len(keys) == 0 {
		p.t.Fatalf("%s: no records were given", out.what)
	}
	left := make([]string, len(keys))
	for i, key := range keys {
		left[i] = p.key(key)
	}
	for len(left) > 0 {
		part := left[:min(len(left), mostSelected)]
		inputs["_keys"] = part
		got := r.run(out, name, inputs)
		if got.Handled == 0 {
			p.t.Fatalf("%s: none of the records were reached", out.what)
		}
		left = append(slices.Clone(got.Rest), left[len(part):]...)
	}

	return out
}

// ActOnAll runs an action, or "delete", on every record of the list, as its
// Tab and Filter leave it. Over 10,000 records it is queued, as in the panel,
// and the worker's job runs here: the test then needs a queue connection, such
// as laraveltest.Queue("database").
func (r *Resource) ActOnAll(name string, values Values) *Outcome {
	p := r.panel
	p.t.Helper()
	out, inputs := r.selecting(name, values)

	query := url.Values{"filter": r.filters}
	if r.tab != "" {
		query.Set("tab", r.tab)
	}
	r.check(decode[listing](p, r.listed(r.url("records")+"?"+query.Encode())))
	// Not the list's own total, which may be capped, cached or missing.
	found := decode[struct {
		Count int  `json:"count"`
		More  bool `json:"more"`
	}](p, r.listed(r.url("matching")+"?"+query.Encode()))
	if found.More {
		hint := ""
		if found.Count == records.MostCounted {
			hint = `: with a worker's queue, such as laraveltest.Queue("database"), the panel takes up to 100,000`
		}
		p.t.Fatalf("%s: more than %d of %s match, too many to select all at once%s", p.who, found.Count, r.slug, hint)
	}
	left := found.Count
	matching := map[string]any{"tab": r.tab, "filter": r.filters, "count": left}
	if left > records.MostCounted {
		matching["left"] = left
		inputs["_matching"] = matching
		r.queue(out, name, inputs, left)

		return out
	}
	for left > 0 {
		matching["left"] = left
		inputs["_matching"] = matching
		got := r.run(out, name, inputs)
		if got.Next == "" {
			break
		}
		left -= got.Handled
		matching["after"] = got.Next
	}

	return out
}

type queuedRun struct {
	ID            int64  `json:"id"`
	State         string `json:"state"`
	Problem       string `json:"problem"`
	Handled       int    `json:"handled"`
	Done          int    `json:"done"`
	NotApplicable int    `json:"not_applicable"`
	Gone          int    `json:"gone"`
	Refused       int    `json:"refused"`
	Failed        int    `json:"failed"`
	Refusals      []struct {
		Key string `json:"key"`
	} `json:"refusals"`
}

func (q queuedRun) unfinished() bool { return q.State == "waiting" || q.State == "running" }

// queue runs an action on more records than the page takes, doing the worker's
// part, and adds what it did to out.
func (r *Resource) queue(out *Outcome, name string, body map[string]any, count int) {
	p := r.panel
	p.t.Helper()
	res := p.client.PostJSON(r.route("queueSelection", "action", name), body)
	switch res.Status {
	case http.StatusAccepted:
	case http.StatusNotFound:
		p.t.Fatalf("%s: %q runs on at most %d records, and %d match", out.what, name, records.MostCounted, count)
	default:
		p.t.Fatalf("%s: status %d: %s", out.what, res.Status, res.Body)
	}
	got := decode[queuedRun](p, res)
	for got.unfinished() {
		before := got.Handled
		// A long run takes several turns.
		attempt := p.client.Attempt(runs.Run{ID: got.ID})
		got = r.queued(out, got.ID)
		if got.unfinished() && got.Handled == before {
			p.t.Fatalf("%s: the run stopped moving after %d records: %v", out.what, before, attempt.Err)
		}
	}
	if got.Failed > 0 {
		p.t.Fatalf("%s: %d failed on an unexpected error: the log says why", out.what, got.Failed)
	}
	if got.State != "done" {
		p.t.Fatalf("%s: it ended as %s after %d records: %s", out.what, got.State, got.Handled, got.Problem)
	}
	out.done = got.Done
	out.skipped = got.NotApplicable + got.Gone
	for _, refusal := range got.Refusals {
		out.refused = append(out.refused, refusal.Key)
	}
	out.unlisted = got.Refused - len(got.Refusals)
	// A run in the page leaves nothing behind, and a user keeps only so many.
	p.client.DeleteJSON(p.client.Route("wheelhouse.api.removeRun", "run", got.ID)).AssertNoContent()
}

// queued is the user's run as the panel lists it.
func (r *Resource) queued(out *Outcome, id int64) queuedRun {
	p := r.panel
	p.t.Helper()
	res := p.client.GetJSON(p.client.Route("wheelhouse.api.runs"))
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: the runs can't be read: status %d", out.what, res.Status)
	}
	list := decode[struct {
		Runs []queuedRun `json:"runs"`
	}](p, res).Runs
	i := slices.IndexFunc(list, func(one queuedRun) bool { return one.ID == id })
	if i < 0 {
		p.t.Fatalf("%s: the run is gone", out.what)
	}

	return list[i]
}

// AssertDone fails unless the action was done on n records.
func (o *Outcome) AssertDone(n int) *Outcome {
	o.panel.t.Helper()
	if o.done != n {
		o.panel.t.Errorf("%s: expected it done on %d records, and it was done on %d", o.what, n, o.done)
	}

	return o
}

// AssertSkipped fails unless n records were left alone because the action
// didn't apply to them or they weren't found.
func (o *Outcome) AssertSkipped(n int) *Outcome {
	o.panel.t.Helper()
	if o.skipped != n {
		o.panel.t.Errorf("%s: expected %d records skipped, and it skipped %d", o.what, n, o.skipped)
	}

	return o
}

// AssertRefused fails unless the record was refused.
func (o *Outcome) AssertRefused(key any) *Outcome {
	o.panel.t.Helper()
	text := o.panel.key(key)
	switch {
	case slices.Contains(o.refused, text):
	case o.unlisted > 0:
		o.panel.t.Errorf("%s: record %s isn't among the first %d refused, which is all a queued run lists; %d more were", o.what, text, len(o.refused), o.unlisted)
	default:
		o.panel.t.Errorf("%s: record %s wasn't refused; these were: %s", o.what, text, strings.Join(o.refused, ", "))
	}

	return o
}

func (r *Resource) actions() screens.ActionNames {
	return laravel.ServicesOf[*screens.Catalog](r.panel.client.Context()).Actions[r.slug]
}

// known fails the test for a name the resource doesn't have, which would read
// as a refusal.
func (r *Resource) known(name string, names []string, kind string) {
	p := r.panel
	p.t.Helper()
	if slices.Contains(names, name) {
		return
	}
	hint := meant(name, names)
	if hint == "" {
		hint = ": it has " + strings.Join(names, ", ")
	}
	p.t.Fatalf("%s has no action %q %s%s", r.slug, name, kind, hint)
}

func (r *Resource) route(name string, params ...any) string {
	r.panel.t.Helper()

	return r.panel.client.Route("wheelhouse.api."+name, append([]any{"resource", r.slug}, params...)...)
}

// sent is an action's inputs as its form sends them.
func (r *Resource) sent(name string, values Values) map[string]*string {
	p := r.panel
	p.t.Helper()
	var asked form
	// Refused the form, the user is refused the run, which says why.
	read := false
	if name != deletion {
		res := p.client.GetJSON(r.route("actionForm", "action", name))
		if read = res.Status == http.StatusOK; read {
			asked = decode[form](p, res)
		}
	}
	if (read || name == deletion) && len(asked.Fields) == 0 && len(values) > 0 {
		p.t.Fatalf("%q on %s takes no inputs, so %v would be ignored", name, r.slug, slices.Sorted(maps.Keys(values)))
	}
	asked.check(r, values, true)

	return p.inputs(asked.blank(), values)
}

func (r *Resource) selecting(name string, values Values) (*Outcome, map[string]any) {
	p := r.panel
	p.t.Helper()
	r.known(name, append(slices.Clone(r.actions().Records), deletion), "on a record")
	inputs := map[string]any{}
	for input, value := range r.sent(name, values) {
		inputs[input] = value
	}

	return &Outcome{panel: p, what: p.who + ": " + name + " on " + r.slug}, inputs
}

type part struct {
	Done          int `json:"done"`
	NotApplicable int `json:"not_applicable"`
	Gone          int `json:"gone"`
	Failures      []struct {
		Key string `json:"key"`
	} `json:"failures"`
	Handled int      `json:"handled"`
	Rest    []string `json:"rest"`
	Next    string   `json:"next"`
	Stopped bool     `json:"stopped"`
}

// run sends one part of a run and adds what it did to out.
func (r *Resource) run(out *Outcome, name string, body map[string]any) part {
	p := r.panel
	p.t.Helper()
	res := p.client.PostJSON(r.route("runSelection", "action", name), body)
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: status %d: %s", out.what, res.Status, res.Body)
	}
	got := decode[part](p, res)
	if got.Stopped {
		p.t.Fatalf("%s: it stopped on an unexpected error after %d records: the log says why", out.what, got.Handled)
	}
	out.done += got.Done
	out.skipped += got.NotApplicable + got.Gone
	for _, failure := range got.Failures {
		out.refused = append(out.refused, failure.Key)
	}

	return got
}
