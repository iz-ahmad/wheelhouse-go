package wheelhouse

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

func (p *Panel[U]) form(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}

	out := described(r, s, s.Form, !s.NoDrafts)
	if err := pickable(r, s.Form, out.Fields); err != nil {
		return web.Fail(err)
	}

	return web.JSON(out)
}

// pickable names, for each picker, the resource its user may add a record to,
// and for each morph_to field the types its user may pick from.
func pickable(r *web.Request, form *screens.Form, fields []api.FormField) error {
	if form == nil {
		return nil
	}
	for i, f := range form.Fields {
		types, err := f.Types(r)
		if err != nil {
			return err
		}
		for _, of := range types {
			fields[i].Types = append(fields[i].Types, api.Choice{Value: of.Slug, Label: translated(r, of.Singular)})
		}
		if f.Related == nil || f.Related.Form == nil {
			continue
		}
		seen, err := may(f.Related.MayViewAny(r))
		if err != nil {
			return err
		}
		creates, err := may(f.Related.MayCreate(r))
		if err != nil {
			return err
		}
		if seen && creates {
			fields[i].Create = f.Related.Slug
		}
	}

	return nil
}

func described(r *web.Request, s *screens.Screen, form *screens.Form, drafts bool) api.Form {
	out := api.Form{
		Singular: translated(r, s.Singular), Drafts: drafts,
		Fields: []api.FormField{}, Layout: api.FormNode{Kind: "stack"},
	}
	if form == nil {
		return out
	}
	for _, f := range form.Fields {
		out.Fields = append(out.Fields, formField(r, f))
	}
	out.Layout = formNode(r, form.Root)

	return out
}

func formField(r *web.Request, f screens.Field) api.FormField {
	toggle := f.Kind == spec.ToggleField
	out := api.FormField{
		Name: f.Name, Label: translated(r, f.Label), Kind: string(f.Kind),
		Help: translated(r, f.Help), Placeholder: translated(r, f.Placeholder),
		Required: f.Required, ReadOnly: f.ReadOnly, OnlyOnCreate: f.OnlyOnCreate,
		Min: f.Min, Max: f.Max, Default: f.Starts(),
		Blank:       toggle && f.Column.Nullable,
		BlankOnNew:  toggle && !f.Column.Nullable && f.Column.HasDefault && f.Default == nil,
		VisibleWhen: f.VisibleWhen,
	}
	out.CurrencyInput = f.CurrencyInput()
	for _, choice := range f.Choices() {
		if choice.Translate {
			choice.Label = translated(r, choice.Label)
		}
		out.Options = append(out.Options, api.Choice{Value: choice.Value, Label: choice.Label})
	}
	for _, code := range f.Currencies {
		out.Currencies = append(out.Currencies, api.Currency{Code: code, Decimals: currency.Decimals(code, f.Cents)})
	}

	return out
}

func formNode(r *web.Request, n spec.Node) api.FormNode {
	switch {
	case n.Field != nil:
		return api.FormNode{Kind: "field", Field: n.Field.Name}
	case n.Column != nil:
		return api.FormNode{Kind: "column", Column: n.Column.Name}
	}
	out := api.FormNode{Kind: n.Kind, Title: translated(r, n.Title), Columns: n.Columns}
	for _, child := range n.Children {
		out.Children = append(out.Children, formNode(r, child))
	}

	return out
}

func (p *Panel[U]) detailPage(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if s.Detail == nil {
		return web.Abort(http.StatusNotFound)
	}
	out := api.Detail{Singular: translated(r, s.Singular), Columns: []api.Column{}, Layout: formNode(r, s.Detail.Root)}
	for _, c := range s.Detail.Columns {
		out.Columns = append(out.Columns, apiColumn(r, c))
	}

	return web.JSON(out)
}

func (p *Panel[U]) record(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	record, err := s.Record(r, r.PathValue("key"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(recordDetail(r, record))
}

func (p *Panel[U]) create(r *web.Request) *web.Response {
	s, via, refused := p.screenThrough(r)
	if refused != nil {
		return refused
	}
	key, err := s.Create(r, via)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(api.Created{Key: key}).WithStatus(http.StatusCreated)
}

func (p *Panel[U]) update(r *web.Request) *web.Response {
	s, via, refused := p.screenThrough(r)
	if refused != nil {
		return refused
	}
	record, err := s.Update(r, r.PathValue("key"), via)
	var stale *screens.Stale
	switch {
	case errors.As(err, &stale):
		return web.JSON(api.Conflict{Message: translated(r, stale.Error()), Current: recordDetail(r, stale.Current)}).WithStatus(stale.StatusCode())
	case err != nil:
		return web.Fail(err)
	}

	return web.JSON(recordDetail(r, record))
}

func (p *Panel[U]) remove(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if err := s.Delete(r, r.PathValue("key")); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) trashed(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	record, err := s.Trashed(r, r.PathValue("key"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(recordDetail(r, record))
}

func (p *Panel[U]) restore(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if err := s.Restore(r, r.PathValue("key")); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) forceDelete(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if err := s.ForceDelete(r, r.PathValue("key")); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) options(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	search, invalid := searched(r)
	if invalid != nil {
		return invalid
	}
	var options []screens.Option
	var more bool
	var err error
	if of := r.URL.Query().Get("type"); of != "" {
		options, more, err = s.MorphOptions(r, r.PathValue("field"), of, search)
	} else {
		options, more, err = s.Options(r, r.PathValue("field"), search)
	}
	if err != nil {
		return web.Fail(err)
	}

	return picked(options, more)
}

// picked answers what a record picker offers.
func picked(options []screens.Option, more bool) *web.Response {
	out := api.Options{Options: []api.Choice{}, More: more}
	for _, o := range options {
		out.Options = append(out.Options, api.Choice{Value: o.Value, Label: o.Label})
	}

	return web.JSON(out)
}

func recordDetail(r *web.Request, record screens.Record) api.RecordDetail {
	out := api.RecordDetail{
		Key: record.Key, Title: record.Title, Version: record.Version, Values: formValues(record.Values),
		CanUpdate: record.MayUpdate, CanDelete: record.MayDelete, Actions: append([]string{}, record.Actions...),
		CanRestore: record.MayRestore, CanForceDelete: record.MayForceDelete, DeletedAt: record.DeletedAt,
	}
	if record.Cells != nil {
		out.Cells = apiCells(r, record.Cells)
	}

	return out
}

func apiCells(r *web.Request, cells map[string]screens.Cell) map[string]api.Cell {
	out := map[string]api.Cell{}
	for name, cell := range cells {
		if cell.Translate {
			cell.Label = translated(r, cell.Label)
		}
		out[name] = api.Cell{Value: cell.Value, Label: cell.Label, Tone: cell.Tone, Currency: cell.Currency, Decimals: cell.Decimals}
	}

	return out
}

func formValues(values map[string]screens.Value) map[string]api.FormValue {
	out := map[string]api.FormValue{}
	for name, v := range values {
		value := api.FormValue{Value: v.Value, Label: v.Label, Hidden: v.Hidden, Values: v.Values, Over: v.Over}
		for _, o := range v.Options {
			value.Options = append(value.Options, api.Choice{Value: o.Value, Label: o.Label})
		}
		out[name] = value
	}

	return out
}
