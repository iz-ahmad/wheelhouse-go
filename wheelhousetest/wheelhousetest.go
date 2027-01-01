// Package wheelhousetest tests an application's panel: who may open it, what
// each user sees and what they may change.
//
//	admin := wheelhousetest.As(t, client, &user)
//	admin.Resource("products").AssertSees(mine.ID).AssertDoesNotSee(theirs.ID)
//
// It goes through the panel's own API, as the browser does, so that the
// policies and rules it meets are the ones users meet.
package wheelhousetest

import (
	"database/sql/driver"
	"encoding"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// Values are what a form sends, by field name. A nil empties the field. Write a
// date or a time as text, as the form does, and the records of a many-to-many
// as a slice of their keys.
type Values map[string]any

// Panel is the panel as one user finds it.
type Panel struct {
	t      testing.TB
	client *laraveltest.Client
	who    string
	limit  int
}

// As is the panel for a signed-in user. The client it is given stays as it was.
func As[U auth.Authenticatable](t testing.TB, client *laraveltest.Client, user *U) *Panel {
	t.Helper()
	panel := AsGuest(t, client)
	panel.client = panel.client.ActingAs(user)
	panel.who = "user " + (*user).AuthIdentifier()

	return panel
}

// AsGuest is the panel for someone who hasn't signed in.
func AsGuest(t testing.TB, client *laraveltest.Client) *Panel {
	t.Helper()

	return &Panel{
		t: t,
		// The header a browser sends from the panel's own pages.
		client: client.NewBrowser().WithHeader("Sec-Fetch-Site", "same-origin"),
		who:    "a guest",
		limit:  10_000,
	}
}

type menu struct {
	Navigation []struct {
		Slug string `json:"slug"`
	} `json:"navigation"`
}

// menu returns the resources in the user's menu, and the status of asking.
func (p *Panel) menu() ([]string, int) {
	p.t.Helper()
	res := p.client.GetJSON(p.client.Route("wheelhouse.api.meta"))
	if res.Status != http.StatusOK {
		return nil, res.Status
	}
	var slugs []string
	for _, item := range decode[menu](p, res).Navigation {
		slugs = append(slugs, item.Slug)
	}

	return slugs, res.Status
}

// AssertOpen fails unless the user may open the panel.
func (p *Panel) AssertOpen() *Panel {
	p.t.Helper()
	if _, status := p.menu(); status != http.StatusOK {
		p.t.Errorf("%s: the panel is closed to them: status %d", p.who, status)
	}

	return p
}

// AssertClosed fails unless the panel refuses the user.
func (p *Panel) AssertClosed() *Panel {
	p.t.Helper()
	if _, status := p.menu(); status != http.StatusUnauthorized && status != http.StatusForbidden {
		p.t.Errorf("%s: the panel isn't closed to them: status %d", p.who, status)
	}

	return p
}

// AssertMenu fails unless the menu holds these resources, in this order, and no
// others.
func (p *Panel) AssertMenu(slugs ...string) *Panel {
	p.t.Helper()
	got, status := p.menu()
	switch {
	case status != http.StatusOK:
		p.t.Errorf("%s: the panel is closed to them: status %d", p.who, status)
	case !slices.Equal(got, slugs):
		p.t.Errorf("%s: the menu holds %v, not %v", p.who, got, slugs)
	}

	return p
}

// SearchResults is what a search of every resource found: the first few
// records of each.
type SearchResults struct {
	panel  *Panel
	text   string
	groups map[string]found
}

type found struct {
	titles []string
	more   bool
}

// Search is what the user finds in the command palette. It fails the test if
// the text is blank or a resource couldn't be searched.
func (p *Panel) Search(text string) *SearchResults {
	p.t.Helper()
	if strings.TrimSpace(text) == "" {
		p.t.Fatalf("%s: nothing is searched for blank text: search for part of a record", p.who)
	}
	res := p.client.GetJSON(p.client.Route("wheelhouse.api.search") + "?" + url.Values{"search": {text}}.Encode())
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: they can't search: status %d", p.who, res.Status)
	}
	answer := decode[struct {
		Groups []struct {
			Slug string `json:"slug"`
			Hits []struct {
				Title string `json:"title"`
			} `json:"hits"`
			More bool `json:"more"`
		} `json:"groups"`
		Missing []string `json:"missing"`
	}](p, res)
	if len(answer.Missing) > 0 {
		p.t.Fatalf("%s: %s couldn't be searched: see what was reported", p.who, strings.Join(answer.Missing, ", "))
	}
	out := &SearchResults{panel: p, text: text, groups: map[string]found{}}
	for _, group := range answer.Groups {
		got := found{more: group.More}
		for _, hit := range group.Hits {
			got.titles = append(got.titles, hit.Title)
		}
		out.groups[group.Slug] = got
	}

	return out
}

// AssertHas fails unless the resource's results hold a record with this title.
func (s *SearchResults) AssertHas(slug, title string) *SearchResults {
	p := s.panel
	p.t.Helper()
	if got := s.of(slug); !slices.Contains(got.titles, title) {
		p.t.Errorf("%s: searching %q didn't find %q in %s, which holds %q", p.who, s.text, title, slug, got.titles)
	}

	return s
}

// AssertLacks fails if the resource's results hold a record with this title, or
// hold too many to tell.
func (s *SearchResults) AssertLacks(slug, title string) *SearchResults {
	p := s.panel
	p.t.Helper()
	switch got := s.of(slug); {
	case slices.Contains(got.titles, title):
		p.t.Errorf("%s: searching %q finds %q in %s", p.who, s.text, title, slug)
	case got.more:
		p.t.Errorf("%s: searching %q finds more in %s than the %d shown: search for more of %q", p.who, s.text, slug, len(got.titles), title)
	}

	return s
}

func (s *SearchResults) of(slug string) found {
	p := s.panel
	p.t.Helper()
	switch catalog := laravel.ServicesOf[*screens.Catalog](p.client.Context()); {
	case !slices.Contains(catalog.Slugs, slug):
		p.t.Errorf("%s: the panel has no resource %s%s", p.who, slug, meant(slug, catalog.Slugs))
	case !slices.Contains(catalog.Searched, slug):
		p.t.Errorf("%s: the palette never searches %s: it needs a Searchable column and a record page, without NoGlobalSearch", p.who, slug)
	}

	return s.groups[slug]
}

// Resource is one resource as the user finds it.
func (p *Panel) Resource(slug string) *Resource {
	return &Resource{panel: p, slug: slug}
}

// Resource is one resource of a panel.
type Resource struct {
	panel *Panel
	slug  string
	tab   string
	// Each is a filter's name, a colon and a value, as in the list's address.
	filters []string
	// where is the advanced filter, as JSON.
	where string
}

// Tab is the resource's list on one of its tabs.
func (r *Resource) Tab(name string) *Resource {
	copied := *r
	copied.tab = name

	return &copied
}

// Filter is the resource's list narrowed by a filter, with the values as they
// are in the address: "live", or "10..50" for a range. Each call adds to the
// others, and listing fails the test if the panel leaves a value out.
func (r *Resource) Filter(name string, values ...string) *Resource {
	copied := *r
	copied.filters = slices.Clone(r.filters)
	for _, value := range values {
		copied.filters = append(copied.filters, name+":"+value)
	}

	return &copied
}

// Where is the resource's list narrowed by an advanced filter, written as the
// address has it: {"all":[["name","contains","chair"]]}. A later call takes the
// place of an earlier one, and listing fails the test if the panel refuses it.
func (r *Resource) Where(expression string) *Resource {
	copied := *r
	copied.where = expression

	return &copied
}

// narrowed says whether the list shows only some of what the user may see.
func (r *Resource) narrowed() bool { return r.tab != "" || len(r.filters) > 0 || r.where != "" }

// query is what narrows the list, as the API takes it.
func (r *Resource) query() url.Values {
	query := url.Values{"filter": r.filters}
	if r.tab != "" {
		query.Set("tab", r.tab)
	}
	if r.where != "" {
		query.Set("where", r.where)
	}

	return query
}

func (r *Resource) url(route string, key ...string) string {
	r.panel.t.Helper()
	params := []any{"resource", r.slug}
	if len(key) > 0 {
		params = append(params, "key", key[0])
	}

	return r.panel.client.Route("wheelhouse.api."+route, params...)
}

// AssertClosed fails unless the resource is out of the user's menu and the API
// refuses it to them.
func (r *Resource) AssertClosed() *Resource {
	p := r.panel
	p.t.Helper()
	if slugs, _ := p.menu(); slices.Contains(slugs, r.slug) {
		p.t.Errorf("%s: %s is in their menu", p.who, r.slug)
	}
	// Someone refused the panel is told nothing about what it has.
	known := laravel.ServicesOf[*screens.Catalog](p.client.Context()).Slugs
	switch status := p.client.GetJSON(r.url("records")).Status; {
	case !slices.Contains(known, r.slug):
		p.t.Errorf("%s: the panel has no resource %s%s: status %d", p.who, r.slug, meant(r.slug, known), status)
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
	default:
		p.t.Errorf("%s: %s isn't closed to them: status %d", p.who, r.slug, status)
	}

	return r
}

// Keys are every record the user finds in the list, in its order.
func (r *Resource) Keys() []string {
	p := r.panel
	p.t.Helper()
	described := decode[struct {
		PerPage []int `json:"per_page"`
	}](p, r.listed(r.url("resource")))
	size := slices.Max(append(described.PerPage, 1))

	query := r.query()
	query.Set("per_page", strconv.Itoa(size))
	var keys []string
	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))
		found := decode[listing](p, r.listed(r.url("records")+"?"+query.Encode()))
		r.check(found)
		for _, record := range found.Data {
			keys = append(keys, record.Key)
		}
		if len(keys) > p.limit {
			p.t.Fatalf("%s: %s has more than %d records: make fewer in the test", p.who, r.slug, p.limit)
		}
		if !found.HasMore {
			return keys
		}
		if found.NextCursor != "" {
			query.Set("cursor", found.NextCursor)
		}
	}
}

type listing struct {
	Data []struct {
		Key string `json:"key"`
	} `json:"data"`
	HasMore bool `json:"has_more"`
	// NextCursor is set by a list paged by cursor, which ignores page.
	NextCursor string `json:"next_cursor"`
	Tab        string `json:"tab"`
	Filters    []struct {
		Name    string `json:"name"`
		Choices []struct {
			Value string `json:"value"`
		} `json:"choices"`
	} `json:"filters"`
}

// check fails the test if the list wasn't narrowed as asked: an assertion on
// all the records could pass without meaning anything.
func (r *Resource) check(found listing) {
	p := r.panel
	p.t.Helper()
	if r.tab != "" && found.Tab != r.tab {
		p.t.Fatalf("%s: %s has no tab %q", p.who, r.slug, r.tab)
	}
	var used []string
	for _, f := range found.Filters {
		for _, choice := range f.Choices {
			used = append(used, f.Name+":"+choice.Value)
		}
	}
	for _, filter := range r.filters {
		if !slices.Contains(used, filter) {
			p.t.Fatalf("%s: %s left out the filter %s", p.who, r.slug, filter)
		}
	}
}

func (r *Resource) listed(url string) *webtest.Response {
	p := r.panel
	p.t.Helper()
	res := p.client.GetJSON(url)
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: %s can't be listed: status %d", p.who, r.slug, res.Status)
	}

	return res
}

// File is what an export wrote.
type File struct {
	panel *Panel
	what  string
	rows  [][]string
}

// Export takes the list away as CSV, on its tab and with its filters. It fails
// the test if the panel refuses.
func (r *Resource) Export() *File {
	p := r.panel
	p.t.Helper()
	// An export ignores what it can't read, so the list is checked first.
	if r.narrowed() {
		r.Keys()
	}
	query := r.query()
	res := p.client.PostJSON(r.url("export")+"?"+query.Encode(), map[string]any{"format": "csv"})
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: %s can't be exported: status %d: %s", p.who, r.slug, res.Status, res.Body)
	}
	rows, err := csv.NewReader(strings.NewReader(res.Body)).ReadAll()
	if err != nil || len(rows) == 0 {
		p.t.Fatalf("%s: %s exports no CSV file: %v", p.who, r.slug, err)
	}

	return &File{panel: p, what: p.who + ": " + r.slug, rows: rows[1:]}
}

// AssertRows fails unless the file holds these rows below its headings, in
// this order. A value is as the file has it: 19.99, true, 2026-12-29, and with
// an apostrophe in front where a spreadsheet would read a formula.
func (f *File) AssertRows(rows ...[]string) *File {
	f.panel.t.Helper()
	if !slices.EqualFunc(f.rows, rows, slices.Equal[[]string]) {
		f.panel.t.Errorf("%s exports %q, not %q", f.what, f.rows, rows)
	}

	return f
}

// AssertSees fails unless each of the records is in the user's list.
func (r *Resource) AssertSees(keys ...any) *Resource {
	p := r.panel
	p.t.Helper()
	listed := r.Keys()
	for _, key := range keys {
		if text := p.key(key); !slices.Contains(listed, text) {
			p.t.Errorf("%s: %s doesn't list record %s", p.who, r.slug, text)
		}
	}

	return r
}

// AssertDoesNotSee fails unless each of the records is in no page of the user's
// list, and isn't found when read, saved or deleted. On a tab or with filters it
// looks at the list alone.
func (r *Resource) AssertDoesNotSee(keys ...any) *Resource {
	p := r.panel
	p.t.Helper()
	listed := r.Keys()
	for _, key := range keys {
		text := p.key(key)
		if slices.Contains(listed, text) {
			p.t.Errorf("%s: %s lists record %s", p.who, r.slug, text)

			continue
		}
		// A tab or a filter leaves records out that the user may still open.
		if r.narrowed() {
			continue
		}
		record := r.url("record", text)
		// Saving and deleting are tried only on a record that reads as missing.
		if status := p.client.GetJSON(record).Status; status != http.StatusNotFound {
			p.t.Errorf("%s: %s record %s is read with status %d, not 404", p.who, r.slug, text, status)

			continue
		}
		if status := p.client.PutJSON(r.url("update", text), map[string]any{}).Status; status != http.StatusNotFound {
			p.t.Errorf("%s: %s record %s is saved with status %d, not 404", p.who, r.slug, text, status)
		}
		if status := p.client.DeleteJSON(r.url("delete", text)).Status; status != http.StatusNotFound {
			p.t.Errorf("%s: %s record %s is deleted with status %d, not 404", p.who, r.slug, text, status)
		}
	}

	return r
}

// AssertShows fails unless a column of the record's page, as Detail lays it
// out, reads want. A badge reads as its label, money with its currency, "9.95
// EUR", and an empty value, or one the user may not see, as "".
func (r *Resource) AssertShows(key any, column, want string) *Resource {
	p := r.panel
	p.t.Helper()
	id := p.key(key)
	res := p.client.GetJSON(r.url("detail"))
	switch res.Status {
	case http.StatusOK:
	case http.StatusNotFound:
		p.t.Fatalf("%s: %s has no page to read a record on: give the resource a Detail", p.who, r.slug)
	default:
		p.t.Fatalf("%s: the page of %s can't be read: status %d", p.who, r.slug, res.Status)
	}
	page := decode[struct {
		Columns []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"columns"`
	}](p, res)

	var names []string
	kind := ""
	for _, c := range page.Columns {
		names = append(names, c.Name)
		if c.Name == column {
			kind = c.Kind
		}
	}
	if !slices.Contains(names, column) {
		p.t.Fatalf("%s: no column %q on the page of %s%s", p.who, column, r.slug, meant(column, names))
	}

	res = r.Record(key)
	if res.Status != http.StatusOK {
		p.t.Fatalf("%s: %s/%s can't be read: status %d", p.who, r.slug, id, res.Status)
	}
	cell := decode[struct {
		Cells map[string]struct {
			Value    *string `json:"value"`
			Label    string  `json:"label"`
			Currency string  `json:"currency"`
			Decimals *int    `json:"decimals"`
		} `json:"cells"`
	}](p, res).Cells[column]

	got := cell.Label
	if got == "" && cell.Value != nil {
		got = *cell.Value
		// An amount of money is sent as a whole number of its smallest unit.
		if kind == "money" {
			got = r.amount(got, cell.Currency, cell.Decimals)
		}
		got = strings.TrimSpace(got + " " + cell.Currency)
	}
	if got != want {
		p.t.Errorf("%s: the %s of %s/%s shows %q, not %q", p.who, column, r.slug, id, got, want)
	}

	return r
}

// Record reads one record.
func (r *Resource) Record(key any) *webtest.Response {
	r.panel.t.Helper()

	return r.panel.client.GetJSON(r.url("record", r.panel.key(key)))
}

// Create saves a new record. A field the test doesn't name starts as the form
// starts it: at its default, or off for a toggle.
func (r *Resource) Create(values Values) *webtest.Response {
	p := r.panel
	p.t.Helper()
	form := r.form()
	form.check(r, values, true)

	return p.client.PostJSON(r.url("create"), p.inputs(form.blank(), values))
}

type form struct {
	Fields []struct {
		Name          string  `json:"name"`
		Kind          string  `json:"kind"`
		Default       *string `json:"default"`
		Blank         bool    `json:"blank"`
		BlankOnNew    bool    `json:"blank_on_new"`
		ReadOnly      bool    `json:"read_only"`
		OnlyOnCreate  bool    `json:"only_on_create"`
		CurrencyInput string  `json:"currency_input"`
		Currencies    []struct {
			Code string `json:"code"`
		} `json:"currencies"`
	} `json:"fields"`
}

// form is empty for a user the form is refused to, and the write says why.
func (r *Resource) form() form {
	p := r.panel
	p.t.Helper()
	res := p.client.GetJSON(r.url("form"))
	if res.Status != http.StatusOK {
		return form{}
	}

	return decode[form](p, res)
}

// check fails the test for a value the panel would ignore, which would let an
// assertion pass without it.
func (f form) check(r *Resource, values Values, creating bool) {
	t := r.panel.t
	t.Helper()
	if len(f.Fields) == 0 {
		return
	}
	taken := map[string]string{"_version": ""}
	var inputs []string
	for _, field := range f.Fields {
		why := ""
		switch {
		case field.ReadOnly:
			why = "is read-only"
		case field.OnlyOnCreate && !creating:
			why = "is set only when a record is created"
		}
		taken[field.Name] = why
		inputs = append(inputs, field.Name)
		if field.CurrencyInput != "" {
			taken[field.CurrencyInput] = why
			inputs = append(inputs, field.CurrencyInput)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		switch why, known := taken[name]; {
		case !known:
			hint := meant(name, inputs)
			if hint == "" {
				hint = ": its inputs are " + strings.Join(inputs, ", ")
			}
			t.Fatalf("no input %q on %s%s", name, r.slug, hint)
		case why != "":
			t.Fatalf("%q on %s %s, so the panel would ignore it: leave it out", name, r.slug, why)
		}
	}
}

// blank is what a new record's form holds before anything is typed.
func (f form) blank() map[string]*string {
	inputs := map[string]*string{}
	for _, field := range f.Fields {
		value := field.Default
		if value == nil && field.Kind == "toggle" && !field.Blank && !field.BlankOnNew {
			value = new("false")
		}
		inputs[field.Name] = value
		if field.CurrencyInput != "" {
			inputs[field.CurrencyInput] = nil
			if len(field.Currencies) == 1 {
				inputs[field.CurrencyInput] = &field.Currencies[0].Code
			}
		}
	}

	return inputs
}

// meant is ", did you mean …?" when one of the known names is close.
func meant(name string, known []string) string {
	if near, ok := problems.Closest(name, known); ok {
		return fmt.Sprintf(", did you mean %q?", near)
	}

	return ""
}

// Update saves a record with these values. The others keep theirs.
func (r *Resource) Update(key any, values Values) *webtest.Response {
	p := r.panel
	p.t.Helper()
	text := p.key(key)

	// The form sends every value it read, and the version it read them at. A
	// record the user can't read has neither, and the save says why.
	inputs := map[string]*string{}
	if read := p.client.GetJSON(r.url("record", text)); read.Status == http.StatusOK {
		record := decode[struct {
			Version string `json:"version"`
			Values  map[string]struct {
				Value *string `json:"value"`
			} `json:"values"`
		}](p, read)
		for name, value := range record.Values {
			inputs[name] = value.Value
		}
		inputs["_version"] = &record.Version
		r.form().check(r, values, false)
	}

	return p.client.PutJSON(r.url("update", text), p.inputs(inputs, values))
}

// Edit changes one field of a record in place, as the list does. values are
// by input name, such as "price" and "price_currency"; an input left out stays.
func (r *Resource) Edit(key any, field string, values Values) *webtest.Response {
	p := r.panel
	p.t.Helper()
	text := p.key(key)

	now := map[string]*string{}
	inputs := []string{field}
	// A record the user can't read has no values, and the edit says why.
	if read := p.client.GetJSON(r.url("record", text)); read.Status == http.StatusOK {
		record := decode[struct {
			Values map[string]struct {
				Value *string `json:"value"`
			} `json:"values"`
		}](p, read)
		for name, value := range record.Values {
			now[name] = value.Value
		}
		inputs = r.form().inputs(r, field, values)
	}
	was, given := map[string]*string{}, map[string]*string{}
	for _, name := range inputs {
		was[name], given[name] = now[name], now[name]
	}

	return p.client.PatchJSON(r.url("editField", text), map[string]any{"field": field, "values": p.inputs(given, values), "was": was})
}

// inputs are those of the field, and the test fails for a field or an input the
// panel would refuse.
func (f form) inputs(r *Resource, name string, values Values) []string {
	t := r.panel.t
	t.Helper()
	var names []string
	for _, field := range f.Fields {
		names = append(names, field.Name)
		if field.Name != name {
			continue
		}
		switch {
		case field.ReadOnly:
			t.Fatalf("%q on %s is read-only, so the panel would refuse the edit", name, r.slug)
		case field.OnlyOnCreate:
			t.Fatalf("%q on %s is set only when a record is created, so the panel would refuse the edit", name, r.slug)
		}
		inputs := []string{name}
		if field.CurrencyInput != "" {
			inputs = append(inputs, field.CurrencyInput)
		}
		for _, input := range slices.Sorted(maps.Keys(values)) {
			if !slices.Contains(inputs, input) {
				t.Fatalf("no input %q on the field %q of %s: it has %s", input, name, r.slug, strings.Join(inputs, ", "))
			}
		}

		return inputs
	}
	if len(f.Fields) > 0 {
		t.Fatalf("no field %q on %s%s", name, r.slug, meant(name, names))
	}

	return []string{name}
}

// Delete deletes a record.
func (r *Resource) Delete(key any) *webtest.Response {
	r.panel.t.Helper()

	return r.panel.client.DeleteJSON(r.url("delete", r.panel.key(key)))
}

// Restore takes a record out of the trash.
func (r *Resource) Restore(key any) *webtest.Response {
	r.panel.t.Helper()

	return r.panel.client.PostJSON(r.url("restore", r.panel.key(key)), nil)
}

// ForceDelete deletes a record in the trash for good.
func (r *Resource) ForceDelete(key any) *webtest.Response {
	r.panel.t.Helper()

	return r.panel.client.DeleteJSON(r.url("forceDelete", r.panel.key(key)))
}

// AssertTrashed fails unless each of the records is in the trash, where the
// user can open it.
func (r *Resource) AssertTrashed(keys ...any) *Resource {
	p := r.panel
	p.t.Helper()
	for _, key := range keys {
		text := p.key(key)
		if status := p.client.GetJSON(r.url("trashed", text)).Status; status != http.StatusOK {
			p.t.Errorf("%s: %s record %s isn't in the trash: reading it there answers %d", p.who, r.slug, text, status)
		}
	}

	return r
}

func (p *Panel) inputs(inputs map[string]*string, values Values) map[string]any {
	p.t.Helper()
	sent := map[string]any{}
	for name, text := range inputs {
		sent[name] = text
	}
	for name, value := range values {
		text, ok := written(value)
		if !ok {
			if keys, is := listed(value); is {
				sent[name] = keys

				continue
			}
			if _, is := dereferenced(value).(time.Time); is {
				p.t.Fatalf("the value of %q is a time.Time: write it as text, \"2006-01-02\" for a date or \"2006-01-02T15:04:05Z\" for a date and time", name)
			}
			p.t.Fatalf("the value of %q is a %T: use a string, a boolean, an integer, a fmt.Stringer or nil", name, value)
		}
		sent[name] = text
	}

	return sent
}

// listed are the keys of a many-to-many field, written from a slice of them.
func listed(value any) ([]string, bool) {
	list := reflect.ValueOf(dereferenced(value))
	if list.Kind() != reflect.Slice || list.Type().Elem().Kind() == reflect.Uint8 {
		return nil, false
	}
	keys := make([]string, 0, list.Len())
	for i := range list.Len() {
		text, ok := written(list.Index(i).Interface())
		if !ok || text == nil {
			return nil, false
		}
		keys = append(keys, *text)
	}

	return keys, true
}

func (p *Panel) key(key any) string {
	p.t.Helper()
	text, ok := written(key)
	// A struct that only describes itself, such as a model passed for its ID,
	// would name no record and read as hidden. So would the key of one that was
	// never saved.
	if !ok || text == nil || *text == "" || *text == "0" || onlyDescribed(dereferenced(key)) {
		p.t.Fatalf("pass the key of a saved record, such as post.ID, not %T(%v)", key, dereferenced(key))
	}

	return *text
}

// written is a value as the panel writes it, and so as a form sends it back:
// nil for an empty field.
func written(value any) (*string, bool) {
	var text string
	switch v := dereferenced(value).(type) {
	case nil:
		return nil, true
	case time.Time:
		return nil, false
	case encoding.TextMarshaler:
		marshaled, err := v.MarshalText()
		if err != nil {
			return nil, false
		}
		text = string(marshaled)
	case driver.Valuer:
		stored, err := v.Value()
		if err != nil {
			return nil, false
		}
		if bytes, is := stored.([]byte); is {
			stored = string(bytes)
		}

		return written(stored)
	default:
		switch r := reflect.ValueOf(v); {
		case r.Kind() == reflect.String:
			text = r.String()
		case r.Kind() == reflect.Bool:
			text = strconv.FormatBool(r.Bool())
		case r.CanInt():
			text = strconv.FormatInt(r.Int(), 10)
		case r.CanUint():
			text = strconv.FormatUint(r.Uint(), 10)
		default:
			described, is := v.(fmt.Stringer)
			if !is {
				return nil, false
			}
			text = described.String()
		}
	}

	return &text, true
}

// dereferenced is what a pointer leads to, nil for a nil one.
func dereferenced(value any) any {
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() {
		return nil
	}

	return v.Interface()
}

func onlyDescribed(value any) bool {
	switch value.(type) {
	case encoding.TextMarshaler, driver.Valuer:
		return false
	}

	return reflect.ValueOf(value).Kind() == reflect.Struct
}

func decode[T any](p *Panel, res *webtest.Response) T {
	p.t.Helper()
	var out T
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		p.t.Fatalf("%s: the panel's answer can't be read: %v", p.who, err)
	}

	return out
}
