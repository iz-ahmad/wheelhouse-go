package wheelhouse

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

const (
	longestViewName = 60
	// Room for an advanced filter, written into an address.
	longestView = 8000
)

type viewForm struct {
	Name  string `json:"name"`
	Query string `json:"query"`
}

func (f *viewForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(longestViewName), rule.NotRegex(`\p{Cc}`)),
		rule.Field(&f.Query, rule.Max(longestView)),
	)
}

// keeper is whose rows the request is about, on a resource the user may open.
func (p *Panel[U]) keeper(r *web.Request) (*screens.Screen, saved.Owner, *web.Response) {
	s, refused := p.screen(r)
	if refused != nil {
		return nil, saved.Owner{}, refused
	}

	return s, saved.Owner{User: (*auth.User[U](r)).AuthIdentifier(), Resource: s.Slug}, nil
}

func (p *Panel[U]) views(r *web.Request) *web.Response {
	s, owner, refused := p.keeper(r)
	if refused != nil {
		return refused
	}
	views, err := saved.Views(r, owner)
	if err != nil {
		return web.Fail(err)
	}
	columns, err := saved.Columns(r, owner)
	if err != nil {
		return web.Fail(err)
	}

	out := api.Views{Views: []api.View{}, Columns: choices(s, columns)}
	for _, v := range views {
		out.Views = append(out.Views, api.View(v))
	}

	return web.JSON(out)
}

func (p *Panel[U]) addView(r *web.Request) *web.Response {
	_, owner, refused := p.keeper(r)
	if refused != nil {
		return refused
	}
	form, invalid := viewInput(r)
	if invalid != nil {
		return invalid
	}
	view, err := saved.Add(r, owner, form.Name, form.Query)
	if err != nil {
		return unsaved(r, err)
	}

	return web.JSON(api.View(view)).WithStatus(http.StatusCreated)
}

func (p *Panel[U]) changeView(r *web.Request) *web.Response {
	_, owner, refused := p.keeper(r)
	if refused != nil {
		return refused
	}
	id, missing := viewID(r)
	if missing != nil {
		return missing
	}
	form, invalid := viewInput(r)
	if invalid != nil {
		return invalid
	}
	view, err := saved.Change(r, owner, id, form.Name, form.Query)
	if err != nil {
		return unsaved(r, err)
	}

	return web.JSON(api.View(view))
}

func (p *Panel[U]) removeView(r *web.Request) *web.Response {
	_, owner, refused := p.keeper(r)
	if refused != nil {
		return refused
	}
	id, missing := viewID(r)
	if missing != nil {
		return missing
	}
	if err := saved.Remove(r, owner, id); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) columns(r *web.Request) *web.Response {
	s, owner, refused := p.keeper(r)
	if refused != nil {
		return refused
	}
	form, err := r.Bind[api.ColumnChoice]()
	if err != nil {
		return web.Fail(err)
	}
	if err := saved.KeepColumns(r, owner, choices(s, form.Columns)); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// choices are those that differ from how the resource lists its columns. The
// first is the way into a record, so it is always shown.
func choices(s *screens.Screen, chosen map[string]bool) map[string]bool {
	out := map[string]bool{}
	for i, c := range s.Columns {
		if shown, ok := chosen[c.Name]; ok && i > 0 && shown == c.Hidden {
			out[c.Name] = shown
		}
	}

	return out
}

func viewInput(r *web.Request) (viewForm, *web.Response) {
	form, err := r.Validate[viewForm]()
	if err != nil {
		return viewForm{}, web.Fail(err)
	}
	if _, err := url.ParseQuery(form.Query); err != nil {
		return viewForm{}, web.Invalid("query", lang.Get(r, "This view can't be read."))
	}
	form.Name = strings.TrimSpace(form.Name)

	return form, nil
}

func viewID(r *web.Request) (int64, *web.Response) {
	id, err := strconv.ParseInt(r.PathValue("view"), 10, 64)
	if err != nil {
		return 0, web.Abort(http.StatusNotFound)
	}

	return id, nil
}

func unsaved(r *web.Request, err error) *web.Response {
	switch {
	case errors.Is(err, saved.ErrNameTaken):
		return web.Invalid("name", lang.Get(r, "You already have a view with this name."))
	case errors.Is(err, saved.ErrTooMany):
		return web.Invalid("name", lang.Get(r, "You have :max views here. Delete one first.", "max", saved.MostViews))
	default:
		return web.Fail(err)
	}
}
