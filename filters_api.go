package wheelhouse

import (
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func (p *Panel[U]) tabCounts(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	counts, err := s.TabCounts(r)
	if err != nil {
		return web.Fail(err)
	}
	out := api.TabCounts{Counts: map[string]api.Counted{}}
	for name, count := range counts {
		out.Counts[name] = apiCounted(count)
	}

	return web.JSON(out)
}

func (p *Panel[U]) filterOptions(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	search, invalid := searched(r)
	if invalid != nil {
		return invalid
	}
	options, more, err := s.FilterOptions(r, r.PathValue("filter"), search)
	if err != nil {
		return web.Fail(err)
	}

	return picked(options, more)
}

// filtered describes the filters the user may use.
func filtered(r *web.Request, offered []screens.Filter) []api.Filter {
	out := []api.Filter{}
	for _, f := range offered {
		described := api.Filter{
			Name: f.Name, Label: translated(r, f.Label), Kind: string(f.Kind), Currency: f.Filter.Currency,
			Moment: f.Kind == spec.DateRangeFilter && f.Column.Family == meta.DateTime,
		}
		if f.Kind == spec.SelectFilter {
			described.Options = chosen(r, f.Choices())
		}
		out = append(out, described)
	}

	return out
}

func tabbed(r *web.Request, s *screens.Screen) []api.Tab {
	out := []api.Tab{}
	for _, t := range s.Tabs {
		out = append(out, api.Tab{Name: t.Name(), Label: translated(r, screens.TabLabel(t)), Count: t.Counted() && s.Total != resource.NoTotal})
	}
	if s.SeesTrash() {
		// The trash is a tab beside the list's own, or beside all of it.
		if len(out) == 0 {
			out = append(out, api.Tab{Name: "all", Label: translated(r, "All")})
		}
		out = append(out, api.Tab{Name: screens.TrashTab, Label: translated(r, "Trash")})
	}

	return out
}

// conditions describes the fields of the advanced filter.
func conditions(r *web.Request, offered []screens.Condition) []api.Condition {
	out := []api.Condition{}
	for _, c := range offered {
		described := api.Condition{
			Name: c.Name, Label: translated(r, c.Label), Kind: string(c.Kind), Operators: c.Operators(),
			Currency: c.Filter.Filter.Currency,
			Moment:   c.Filter.Kind == spec.DateRangeFilter && c.Column.Family == meta.DateTime,
		}
		if c.Filter.Kind == spec.SelectFilter {
			described.Options = chosen(r, c.Choices())
		}
		out = append(out, described)
	}

	return out
}

// Labels of the application's are translated, and text from its records isn't.
func chosen(r *web.Request, choices []screens.Choice) []api.Choice {
	out := []api.Choice{}
	for _, c := range choices {
		if c.Translate {
			c.Label = translated(r, c.Label)
		}
		out = append(out, api.Choice{Value: c.Value, Label: c.Label})
	}

	return out
}
