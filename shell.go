package wheelhouse

import (
	"encoding/json"

	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/assets"
)

type page struct {
	Title  string
	Hint   string
	Config string
	Script string
	Styles []string
}

// No query strings: lazy chunks import the plain URL, which would load twice.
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
