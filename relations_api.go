package wheelhouse

import (
	"slices"
	"unicode/utf8"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

func (p *Panel[U]) attach(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if err := s.Attach(r, r.PathValue("key"), r.PathValue("relation")); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) detach(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	sent, err := r.JSON[screens.LinkRequest]()
	if err != nil {
		return web.Fail(err)
	}
	long := func(key string) bool { return utf8.RuneCountInString(key) > longestKey }
	if slices.ContainsFunc(sent.Keys, long) {
		return web.Invalid("keys", lang.Get(r, "Reload the page and try again."))
	}
	if err := s.Detach(r, r.PathValue("key"), r.PathValue("relation"), sent.Keys); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) linkValues(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	record, err := s.LinkValues(r, r.PathValue("key"), r.PathValue("relation"), r.PathValue("related"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(api.LinkValues{Title: record.Title, Values: formValues(record.Values)})
}

func (p *Panel[U]) editLink(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if err := s.EditLink(r, r.PathValue("key"), r.PathValue("relation"), r.PathValue("related")); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) linkOptions(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	search, invalid := searched(r)
	if invalid != nil {
		return invalid
	}
	options, more, err := s.Attachable(r, r.PathValue("key"), r.PathValue("relation"), search)
	if err != nil {
		return web.Fail(err)
	}

	return picked(options, more)
}
