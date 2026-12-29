package wheelhouse

import (
	"fmt"
	"os"

	"go.laravel.com/lang"
	"go.laravel.com/number"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
)

// The most columns a request may name.
const mostExportColumns = 200

func (p *Panel[U]) export(r *web.Request) *web.Response {
	s, refused := p.screen(r)
	if refused != nil {
		return refused
	}
	if err := s.MayExport(r); err != nil {
		return web.Fail(err)
	}
	e, invalid := exporting(r)
	if invalid != nil {
		return invalid
	}

	direct := p.cfg.Exports.Direct
	keys, more, err := s.Exported(r, e, direct)
	if err != nil {
		return web.Fail(err)
	}
	if more {
		return web.Invalid("export", lang.Get(r, "More than :count records match. Narrow the list with filters or a search, and export again.", "count", number.Format(direct)))
	}

	path, err := written(r, s, e, keys)
	if err != nil {
		return web.Fail(err)
	}

	return web.Download(path, s.ExportName(r, e.Format)).WithHeader("Content-Type", e.Format.ContentType())
}

// written is the export in a temporary file, removed after the response. All of
// it is written before any is sent: a file that ends early, at a failure or
// when the server stops, can look whole to a browser or a proxy.
func written(r *web.Request, s *screens.Screen, e screens.Export, keys []any) (string, error) {
	file, err := os.CreateTemp("", "wheelhouse-export-*."+string(e.Format))
	if err != nil {
		return "", fmt.Errorf("wheelhouse: creating a file for the export: %w", err)
	}
	path := file.Name()
	r.AfterResponse(func() { _ = os.Remove(path) }) // The system clears what stays.

	err = s.WriteExport(r, e, keys, file, nil)
	if closed := file.Close(); err == nil && closed != nil {
		err = fmt.Errorf("wheelhouse: writing the export: %w", closed)
	}

	return path, err
}

// exporting is what the request asks to be written, within what a request may
// hold.
func exporting(r *web.Request) (screens.Export, *web.Response) {
	request, invalid := narrowing(r)
	if invalid != nil {
		return screens.Export{}, invalid
	}
	request.Sort = r.URL.Query().Get("sort")

	sent, err := r.JSON[api.ExportInput]()
	if err != nil {
		return screens.Export{}, web.Fail(err)
	}
	format := sheet.Format(sent.Format)
	switch {
	case format != sheet.CSV && format != sheet.Excel:
		return screens.Export{}, web.Invalid("format", lang.Get(r, "Choose CSV or Excel."))
	case len(sent.Columns) > mostExportColumns:
		return screens.Export{}, web.Invalid("columns", lang.Get(r, "Reload the page and try again."))
	case len(sent.Keys) > screens.MostSelected:
		return screens.Export{}, web.Invalid("keys", lang.Get(r, "Select at most 100 records at a time."))
	}

	return screens.Export{Request: request, Columns: sent.Columns, Keys: sent.Keys, Format: format}, nil
}
