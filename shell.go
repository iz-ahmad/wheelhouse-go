package wheelhouse

import (
	"encoding/json"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/assets"
)

// page is the data of the panel's views.
type page struct {
	Title string
	// Hint tells a developer how to fix what the page says.
	Hint string
	// Config is the JSON the interface starts with.
	Config string
	Script string
	Styles []string
}

// links are the URLs of the files a page loads. They have no query string:
// lazy chunks import the script by its plain URL, and another URL would load
// it twice.
type links struct {
	script string
	styles []string
}

func linksTo(path string, entry assets.Entry) links {
	base := path + "/assets/"
	to := links{script: base + entry.Script}
	for _, style := range entry.Styles {
		to.styles = append(to.styles, base+style)
	}

	return to
}

// shell is the page the interface runs in. Every path below the panel's
// answers with it, so that links into the interface work.
func (p *Panel[U]) shell(*web.Request) *web.Response {
	settings, err := json.Marshal(map[string]string{
		"path":    p.cfg.Path,
		"apiBase": p.cfg.Path + "/api/v1",
		"brand":   p.cfg.Brand.Name,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.View("wheelhouse::shell", page{
		Title:  p.cfg.Brand.Name,
		Config: string(settings),
		Script: p.links.script,
		Styles: p.links.styles,
	})
}

// meta answers GET {path}/api/v1/meta.
func (p *Panel[U]) meta(r *web.Request) *web.Response {
	return web.JSON(api.Meta{
		Version: Version,
		Brand:   p.cfg.Brand.Name,
		Path:    p.cfg.Path,
		// The same form as the page's lang attribute.
		Locale: strings.ReplaceAll(lang.Locale(r), "_", "-"),
	})
}
