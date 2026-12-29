package wheelhouse

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/number"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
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
	// A selection is never queued.
	if more && p.cfg.Exports.Queue && len(e.Keys) == 0 {
		return p.queue(r, s, e)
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

func (p *Panel[U]) queue(r *web.Request, s *screens.Screen, e screens.Export) *web.Response {
	kept, err := p.runner.Start(r, userID[U](r), s, e)
	switch {
	case errors.Is(err, saved.ErrTooMany):
		return web.Invalid("export", lang.Get(r, "You have too many exports. Wait for one to finish, or delete one on the Exports page."))
	case err != nil:
		return web.Fail(err)
	}

	return web.JSON(p.apiExport(r, kept)).WithStatus(http.StatusAccepted)
}

func userID[U auth.Authenticatable](r *web.Request) string {
	return (*auth.User[U](r)).AuthIdentifier()
}

// hasExports says there is an Exports page: with a queue, or while the user has
// files from when there was one.
func (p *Panel[U]) hasExports(r *web.Request) bool {
	if p.cfg.Exports.Queue {
		return true
	}
	found, err := saved.Exports(r, userID[U](r))
	if err != nil {
		// The menu works without the link.
		laravel.Report(r, fmt.Errorf("wheelhouse: looking for exports: %w", err))
	}

	return len(found) > 0
}

func (p *Panel[U]) exports(r *web.Request) *web.Response {
	found, err := p.runner.Listed(r, userID[U](r))
	switch {
	case err != nil:
		return web.Fail(err)
	case len(found) == 0 && !p.cfg.Exports.Queue:
		return web.Fail(web.Errorf(http.StatusNotFound, "Not Found"))
	}
	out := api.Exports{Exports: []api.Export{}}
	for _, e := range found {
		out.Exports = append(out.Exports, p.apiExport(r, e))
	}

	return web.JSON(out)
}

func (p *Panel[U]) apiExport(r *web.Request, e saved.Export) api.Export {
	label := e.Resource
	if s, ok := p.screenOf(e.Resource); ok {
		label = translated(r, s.Label)
	}

	return api.Export{
		ID: e.ID, Resource: e.Resource, Label: label, Format: e.Format, Name: e.Name,
		State: string(e.State), Problem: e.Problem, Done: e.Done, Total: e.Total, Size: e.Size,
		ExpiresAt: e.ExpiresAt.UTC().Format(time.RFC3339), CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
		Slow: e.State == saved.Waiting && date.Now(r).Sub(e.CreatedAt) > time.Minute,
	}
}

func (p *Panel[U]) screenOf(slug string) (*screens.Screen, bool) {
	i := slices.IndexFunc(p.screens, func(s *screens.Screen) bool { return s.Slug == slug })
	if i < 0 {
		return nil, false
	}

	return p.screens[i], true
}

// An id that is no number is nobody's export.
func exportID(r *web.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("export"), 10, 64)

	return id
}

func (p *Panel[U]) removeExport(r *web.Request) *web.Response {
	if err := p.runner.Remove(r, userID[U](r), exportID(r)); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (p *Panel[U]) exportFile(r *web.Request) *web.Response {
	e, err := saved.ExportOf(r, userID[U](r), exportID(r))
	if err != nil {
		return web.Fail(err)
	}
	s, ok := p.screenOf(e.Resource)
	if !ok || e.State != saved.Ready || !e.ExpiresAt.After(date.Now(r)) {
		return web.Fail(web.Errorf(http.StatusNotFound, "Not Found"))
	}
	// The right may have gone since the file was written.
	if err := s.MayExport(r); err != nil {
		return web.Fail(err)
	}

	return web.DiskDownload(p.runner.Disk(r), e.Path, e.Name).WithHeader("Content-Type", sheet.Format(e.Format).ContentType())
}
