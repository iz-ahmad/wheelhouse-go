package wheelhouse

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/indexes"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

const (
	defaultPerPage = 25
	longestSearch  = 100
)

func perPageChoices() []int { return []int{10, defaultPerPage, 50, 100} }

func (p *Panel[U]) meta(r *web.Request) *web.Response {
	navigation := []api.NavigationItem{}
	shown, err := p.visible(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, s := range shown {
		create, err := may(s.MayCreate(r))
		if err != nil {
			return web.Fail(err)
		}
		pages, err := pageActions(r, s)
		if err != nil {
			return web.Fail(err)
		}
		navigation = append(navigation, api.NavigationItem{
			Slug: s.Slug, Label: translated(r, s.Label), Icon: s.Icon, Group: translated(r, s.Group), Count: s.Count,
			Singular: translated(r, s.Singular), CanCreate: create, Actions: pages,
		})
	}

	return web.JSON(api.Meta{
		Version:     Version,
		Brand:       p.cfg.Brand.Name,
		Path:        p.cfg.Path,
		Locale:      strings.ReplaceAll(lang.Locale(r), "_", "-"),
		User:        signedIn(auth.User[U](r)),
		Navigation:  navigation,
		Preferences: readPreferences(r),
		Tasks:       p.hasTasks(r),
	})
}

func (p *Panel[U]) counts(r *web.Request) *web.Response {
	shown, err := p.visible(r)
	if err != nil {
		return web.Fail(err)
	}

	counts := map[string]api.Counted{}
	for _, s := range shown {
		if !s.Count || s.Total == resource.NoTotal {
			continue
		}
		count, err := s.Source.Count(r, records.Query{Scope: s.Visible(r), Total: records.Counting(s.Total)})
		if err != nil {
			return web.Fail(err)
		}
		counts[s.Slug] = apiCounted(count)
	}

	return web.JSON(api.Counts{Counts: counts})
}

func (p *Panel[U]) resource(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}

	out := api.Resource{
		Slug: s.Slug, Label: translated(r, s.Label), Singular: translated(r, s.Singular), Sort: s.Sort,
		PerPage: perPageChoices(), Paging: pagingOf(s), Columns: []api.Column{}, CanView: s.Policy == nil || s.Policy.Has("view"), Detail: s.Detail != nil,
	}
	create, err := may(s.MayCreate(r))
	if err != nil {
		return web.Fail(err)
	}
	out.CanCreate = create
	if out.PageActions, err = pageActions(r, s); err != nil {
		return web.Fail(err)
	}
	out.Actions, out.CanDelete = recordActions(r, s), s.Policy == nil || s.Policy.Has("delete")
	for i := range out.Actions {
		out.Actions[i].Queue = p.queued && s.Queueable(out.Actions[i].Name)
	}
	out.MostMatching = p.mostMatching()
	out.BulkDelete = out.CanDelete && !s.NoBulkDelete
	if out.CanExport, err = may(s.MayExport(r)); err != nil {
		return web.Fail(err)
	}
	if s.Trash {
		out.Trash, out.CanRestore, out.CanForceDelete = true, s.Can("restore"), s.Can("forceDelete")
		out.BulkForceDelete = out.CanForceDelete && !s.NoBulkDelete
	}
	for _, c := range s.Columns {
		out.Searchable = out.Searchable || c.Searchable
		out.Columns = append(out.Columns, apiColumn(r, c))
	}
	offered, err := s.Offered(r)
	if err != nil {
		return web.Fail(err)
	}
	out.Filters, out.Tabs = filtered(r, offered), tabbed(r, s)
	fields, err := s.OfferedConditions(r)
	if err != nil {
		return web.Fail(err)
	}
	out.Conditions = conditions(r, fields)
	if out.Tables, err = tablesOf(r, s); err != nil {
		return web.Fail(err)
	}

	return web.JSON(out)
}

// tablesOf are the tables of related records the user may open.
func tablesOf(r *web.Request, s *screens.Screen) ([]api.Table, error) {
	out := []api.Table{}
	for _, t := range s.Tables {
		seen, err := may(t.Of.MayViewAny(r))
		if err != nil {
			return nil, err
		}
		if !seen {
			continue
		}
		creates, err := may(t.Of.MayCreateUnder(r, t))
		if err != nil {
			return nil, err
		}
		table := api.Table{
			Name: t.Name, Label: translated(r, t.Label), Slug: t.Of.Slug, Singular: translated(r, t.Of.Singular),
			Creates: creates, One: t.One(), Links: t.Links,
			Hidden: append([]string{}, t.Hidden...), Fixed: append([]string{}, t.Fixed...), KeyField: t.KeyField,
			PivotColumns: []api.Column{},
			PivotForm:    api.Form{Singular: translated(r, t.Of.Singular), Fields: []api.FormField{}, Layout: api.FormNode{Kind: "stack"}},
		}
		if t.Pivot != nil {
			for _, c := range t.Pivot.Columns {
				table.PivotColumns = append(table.PivotColumns, apiColumn(r, c))
			}
			table.PivotForm = described(r, t.Pivot, t.Pivot.Form, false)
		}
		out = append(out, table)
	}

	return out, nil
}

func (p *Panel[U]) records(r *web.Request) *web.Response {
	s, via, refused := p.screenThrough(r)
	if refused != nil {
		return refused
	}

	query := r.URL.Query()
	request, invalid := narrowing(r)
	if invalid != nil {
		return invalid
	}
	page, err := strconv.Atoi(query.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	perPage, err := strconv.Atoi(query.Get("per_page"))
	if err != nil || !slices.Contains(perPageChoices(), perPage) {
		perPage = defaultPerPage
	}

	request.Sort, request.Page, request.Via = query.Get("sort"), r.Page(perPage), via
	request.Page.Number, request.Cursor = page, query.Get("cursor")
	list, err := s.List(r, request)
	if err != nil {
		return web.Fail(err)
	}
	// A table's query has a condition the advice wouldn't know of.
	if via == "" {
		p.advise(r, s, list)
	}

	out := api.Records{
		Data: []api.Record{}, Page: page, PerPage: perPage, HasMore: list.More, Sort: list.Sort,
		Tab: list.Tab, Filters: []api.AppliedFilter{}, Where: []api.AppliedWhere{}, SearchFallback: list.Fallback,
	}
	if list.Total != nil {
		out.Total, out.TotalCapped = &list.Total.N, list.Total.More
	}
	if list.Next != "" {
		out.NextCursor = &list.Next
	}
	if list.Previous != "" {
		out.PreviousCursor = &list.Previous
	}
	for _, f := range list.Filters {
		out.Filters = append(out.Filters, api.AppliedFilter{Name: f.Name, Choices: chosen(r, f.Choices)})
	}
	for _, w := range list.Where {
		out.Where = append(out.Where, api.AppliedWhere{Field: w.Field, Choices: chosen(r, w.Choices)})
	}
	for _, row := range list.Rows {
		out.Data = append(out.Data, api.Record{Key: row.Key, Cells: apiCells(r, row.Cells)})
	}

	return web.JSON(out)
}

// advise says in the log which index a large list lacked, after the answer.
func (p *Panel[U]) advise(r *web.Request, s *screens.Screen, list screens.List) {
	if p.advisor == nil {
		return
	}
	filters := make([]string, len(list.Filters))
	for i, f := range list.Filters {
		filters[i] = f.Name
	}
	needs := indexes.Asked(s, records.IndexingOf(r), list.Sort, filters, list.Tab == screens.TrashTab)
	r.Background(func(ctx context.Context) error {
		return p.advisor.Check(ctx, s.Model.Table, needs)
	})
}

func pagingOf(s *screens.Screen) string {
	if s.Paging == resource.CursorPaging {
		return "cursor"
	}

	return "numbered"
}

func apiCounted(c records.Counted) api.Counted {
	return api.Counted{Count: c.N, More: c.More}
}

// narrowing is the tab, search, filters and advanced filter a request asks
// about.
func narrowing(r *web.Request) (screens.Request, *web.Response) {
	search, invalid := searched(r)
	if invalid != nil {
		return screens.Request{}, invalid
	}
	query := r.URL.Query()
	filters := query["filter"]
	if len(filters) > screens.MostFilterValues {
		return screens.Request{}, web.Invalid("filter", lang.Get(r, "Choose :max filter values or fewer.", "max", screens.MostFilterValues))
	}

	where := query.Get("where")
	if long := tooLong(r, where); long != nil {
		return screens.Request{}, long
	}

	return screens.Request{Search: search, Tab: query.Get("tab"), Filters: filters, Where: where}, nil
}

func (p *Panel[U]) matching(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	request, invalid := narrowing(r)
	if invalid != nil {
		return invalid
	}

	counted, err := s.Matching(r, request, p.mostMatching())
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(apiCounted(counted))
}

func (p *Panel[U]) totals(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	request, invalid := narrowing(r)
	if invalid != nil {
		return invalid
	}

	totals, fallback, err := s.Totals(r, request)
	if err != nil {
		return web.Fail(err)
	}

	out := api.Totals{Data: map[string][]api.Total{}, SearchFallback: fallback}
	for column, list := range totals {
		for _, total := range list {
			values := []api.TotalValue{}
			for _, v := range total.Values {
				values = append(values, api.TotalValue{Value: v.Value, Currency: v.Currency, Decimals: v.Decimals})
			}
			out.Data[column] = append(out.Data[column], api.Total{Of: total.Of, Kind: string(total.Kind), Values: values, More: total.More})
		}
	}

	return web.JSON(out)
}

// tooLong refuses an advanced filter that is longer than one may be.
func tooLong(r *web.Request, where string) *web.Response {
	if utf8.RuneCountInString(where) > screens.LongestWhere {
		return web.Invalid("where", lang.Get(r, "Use an advanced filter of :max characters or fewer.", "max", screens.LongestWhere))
	}

	return nil
}

// searched is the request's search text, if it is short enough.
func searched(r *web.Request) (string, *web.Response) {
	search := r.URL.Query().Get("search")
	if utf8.RuneCountInString(search) > longestSearch {
		return "", web.Invalid("search", lang.Get(r, "Search for :max characters or fewer.", "max", longestSearch))
	}

	return search, nil
}

// screen is the resource the request names, if the user may open it. Only a
// list, a create and a save take ?via=, so it is refused here, never ignored.
func apiColumn(r *web.Request, c screens.Column) api.Column {
	out := api.Column{
		Name: c.Name, Label: translated(r, c.Label), Kind: string(c.Kind), Help: translated(r, c.Help),
		Sortable: c.Sortable, Since: c.Since, Hidden: c.Hidden, Edits: c.Edits,
		Blank:  c.Edits != "" && c.Kind == spec.Boolean && c.Field.Nullable,
		Totals: append([]string{}, c.Totals...),
	}
	// Display's values are text of the application's own.
	if c.Display != nil {
		out.Kind, out.Since = string(spec.Text), false
	}

	return out
}

func (p *Panel[U]) screen(r *web.Request) (*screens.Screen, *web.Response) {
	s, via, refused := p.screenThrough(r)
	if refused == nil && via != "" {
		return nil, web.Invalid("via", lang.Get(r, "This request can't be narrowed to a record's relationship."))
	}

	return s, refused
}

// screenThrough is screen with the request's ?via=, which an empty or repeated
// one doesn't pass for.
func (p *Panel[U]) screenThrough(r *web.Request) (*screens.Screen, string, *web.Response) {
	at := slices.IndexFunc(p.screens, func(s *screens.Screen) bool { return s.Slug == r.PathValue("resource") })
	if at < 0 {
		return nil, "", web.Abort(http.StatusNotFound)
	}
	if err := p.screens[at].MayViewAny(r); err != nil {
		return nil, "", web.Fail(err)
	}
	via, asked := r.URL.Query()["via"]
	if !asked {
		return p.screens[at], "", nil
	}
	if len(via) != 1 || via[0] == "" {
		return nil, "", web.Abort(http.StatusNotFound)
	}

	return p.screens[at], via[0], nil
}

// The resources the user may open. A refusal hides one; any other error is
// the request's.
func (p *Panel[U]) visible(r *web.Request) ([]*screens.Screen, error) {
	var shown []*screens.Screen
	for _, s := range p.screens {
		err := s.MayViewAny(r)
		var denial *auth.Denial
		switch {
		case err == nil:
			shown = append(shown, s)
		case !errors.As(err, &denial):
			return nil, err
		}
	}

	return shown, nil
}

func translated(r *web.Request, text string) string {
	if text == "" {
		return ""
	}

	return lang.Get(r, text)
}

// signedIn names the user by their model's title column.
func signedIn[U auth.Authenticatable](user *U) api.User {
	out := api.User{ID: (*user).AuthIdentifier(), Name: (*user).AuthIdentifier()}

	model, err := meta.Of(reflect.TypeFor[U]())
	if err != nil {
		return out
	}
	value := reflect.ValueOf(user).Elem()
	if title := model.Title(); title.Name != model.Key.Name {
		if name := screens.Text(value, title); name != "" {
			out.Name = name
		}
	}
	if email, ok := model.Column("email"); ok && !email.Secret && !email.Hidden {
		out.Email = screens.Text(value, email)
	}

	return out
}
