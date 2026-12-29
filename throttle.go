package wheelhouse

import (
	"errors"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// What one user may ask of the panel, far above a person and far below a
// script.
const (
	exportsPerMinute  = 10
	exportsPerDay     = 100
	findsPerMinute    = 240
	changesPerMinute  = 300
	searchesPerMinute = 120
)

// spend counts one of the user's requests of a group, and answers a refusal
// once the limit is reached.
func (p *Panel[U]) spend(r *web.Request, group string, limit rate.Limit, more ...rate.Limit) *web.Response {
	_, err := rate.Attempt(r, "wheelhouse:"+group+":"+(*auth.User[U](r)).AuthIdentifier(), limit, more...)
	if err == nil {
		return nil
	}
	var tooMany *rate.TooManyAttemptsError
	// What reads every record is refused when it can't be counted. The rest
	// goes on, so that a broken cache doesn't stop people from working.
	if errors.As(err, &tooMany) || group == "export" || group == "search" {
		return web.Fail(err)
	}
	laravel.Report(r, fmt.Errorf("wheelhouse: counting a %s request: %w", group, err))

	return nil
}

// limited wraps the handlers of one group.
func (p *Panel[U]) limited(group string, h web.Handler, limit rate.Limit, more ...rate.Limit) web.Handler {
	return func(r *web.Request) *web.Response {
		if refused := p.spend(r, group, limit, more...); refused != nil {
			return refused
		}

		return h(r)
	}
}

// find limits what searches a table.
func (p *Panel[U]) find(h web.Handler) web.Handler {
	return p.limited("find", h, rate.PerMinute(findsPerMinute))
}

// searching limits a list's handler only when there is text to search for, or
// an advanced filter, which can cost as much.
func (p *Panel[U]) searching(h web.Handler) web.Handler {
	found := p.find(h)

	return func(r *web.Request) *web.Response {
		query := r.URL.Query()
		if screens.CleanSearch(query.Get("search")) == "" && query.Get("where") == "" {
			return h(r)
		}

		return found(r)
	}
}

// change limits what writes. A live check of a form writes nothing, and costs
// what a search does.
func (p *Panel[U]) change(h web.Handler) web.Handler {
	changed, checked := p.limited("change", h, rate.PerMinute(changesPerMinute)), p.find(h)

	return func(r *web.Request) *web.Response {
		if r.IsPrecognitive() {
			return checked(r)
		}

		return changed(r)
	}
}
