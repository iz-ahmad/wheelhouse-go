package wheelhouse

import (
	"errors"

	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

func (p *Panel[U]) editField(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	edit, err := r.JSON[api.FieldEdit]()
	if err != nil {
		return web.Fail(err)
	}
	record, err := s.Edit(r, r.PathValue("key"), screens.FieldEdit{Field: edit.Field, Values: edit.Values, Was: edit.Was})
	var moved *screens.Moved
	switch {
	case errors.As(err, &moved):
		return web.JSON(api.FieldConflict{Message: translated(r, moved.Error()), Values: formValues(moved.Values)}).WithStatus(moved.StatusCode())
	case err != nil:
		return web.Fail(err)
	}

	return web.JSON(recordDetail(r, record))
}
