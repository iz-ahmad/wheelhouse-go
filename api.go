package wheelhouse

import (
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
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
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
	})
}

func (p *Panel[U]) counts(r *web.Request) *web.Response {
	shown, err := p.visible(r)
	if err != nil {
		return web.Fail(err)
	}

	counts := map[string]int{}
	for _, s := range shown {
		if !s.Count {
			continue
		}
		count, err := s.Source.Count(r, s.Visible(r), nil)
		if err != nil {
			return web.Fail(err)
		}
		counts[s.Slug] = count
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
		PerPage: perPageChoices(), Columns: []api.Column{}, CanView: s.Policy == nil || s.Policy.Has("view"),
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
	out.BulkDelete = out.CanDelete && !s.NoBulkDelete
	for _, c := range s.Columns {
		out.Searchable = out.Searchable || c.Searchable
		column := api.Column{
			Name: c.Name, Label: translated(r, c.Label), Kind: string(c.Kind), Help: translated(r, c.Help),
			Sortable: c.Sortable, Since: c.Since, Hidden: c.Hidden, Edits: c.Edits,
			Blank:  c.Edits != "" && c.Kind == spec.Boolean && c.Field.Nullable,
			Totals: append([]string{}, c.Totals...),
		}
		// Display's values are text of the application's own.
		if c.Display != nil {
			column.Kind, column.Since = string(spec.Text), false
		}
		out.Columns = append(out.Columns, column)
	}
	offered, err := s.Offered(r)
	if err != nil {
		return web.Fail(err)
	}
	out.Filters, out.Tabs = filtered(r, offered), tabbed(r, s)

	return web.JSON(out)
}

func (p *Panel[U]) records(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}

	query := r.URL.Query()
	search, invalid := searched(r)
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

	filters := query["filter"]
	if len(filters) > screens.MostFilterValues {
		return web.Invalid("filter", lang.Get(r, "Choose :max filter values or fewer.", "max", screens.MostFilterValues))
	}

	request := screens.Request{Search: search, Sort: query.Get("sort"), Page: r.Page(perPage), Tab: query.Get("tab"), Filters: filters}
	request.Page.Number = page
	list, err := s.List(r, request)
	if err != nil {
		return web.Fail(err)
	}

	out := api.Records{
		Data: []api.Record{}, Page: page, PerPage: perPage, Total: list.Total, HasMore: list.More, Sort: list.Sort,
		Tab: list.Tab, Filters: []api.AppliedFilter{}, SearchFallback: list.Fallback,
	}
	for _, f := range list.Filters {
		out.Filters = append(out.Filters, api.AppliedFilter{Name: f.Name, Choices: chosen(r, f.Choices)})
	}
	for _, row := range list.Rows {
		record := api.Record{Key: row.Key, Cells: map[string]api.Cell{}}
		for name, cell := range row.Cells {
			if cell.Translate {
				cell.Label = translated(r, cell.Label)
			}
			record.Cells[name] = api.Cell{Value: cell.Value, Label: cell.Label, Tone: cell.Tone, Currency: cell.Currency, Decimals: cell.Decimals}
		}
		out.Data = append(out.Data, record)
	}

	return web.JSON(out)
}

func (p *Panel[U]) totals(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}

	query := r.URL.Query()
	search, invalid := searched(r)
	if invalid != nil {
		return invalid
	}
	filters := query["filter"]
	if len(filters) > screens.MostFilterValues {
		return web.Invalid("filter", lang.Get(r, "Choose :max filter values or fewer.", "max", screens.MostFilterValues))
	}

	totals, fallback, err := s.Totals(r, screens.Request{Search: search, Tab: query.Get("tab"), Filters: filters})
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

// searched is the request's search text, if it is short enough.
func searched(r *web.Request) (string, *web.Response) {
	search := r.URL.Query().Get("search")
	if utf8.RuneCountInString(search) > longestSearch {
		return "", web.Invalid("search", lang.Get(r, "Search for :max characters or fewer.", "max", longestSearch))
	}

	return search, nil
}

// screen is the resource the request names, if the user may open it.
func (p *Panel[U]) screen(r *web.Request) (*screens.Screen, *web.Response) {
	at := slices.IndexFunc(p.screens, func(s *screens.Screen) bool { return s.Slug == r.PathValue("resource") })
	if at < 0 {
		return nil, web.Abort(http.StatusNotFound)
	}
	if err := p.screens[at].MayViewAny(r); err != nil {
		return nil, web.Fail(err)
	}

	return p.screens[at], nil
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
