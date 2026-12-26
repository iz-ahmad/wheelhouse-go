package wheelhouse

import (
	"encoding/json"
	"slices"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/assets"
	"github.com/iz-ahmad/wheelhouse-go/internal/messages"
	"github.com/iz-ahmad/wheelhouse-go/internal/theme"
)

type page struct {
	Title  string
	Hint   string
	Config string
	Script string
	Styles []string
	Fonts  []string
	// Dir is the text's direction, and Theme is empty to follow the system.
	Dir, Theme, Favicon string
	Accent              theme.Tones
	Brand               Brand
	SignIn              *signInFields
	SignedInAs, SignOut string
	SignInAgain         string
	Status              string
}

// frame is how the panel's own pages look.
type frame struct {
	brand  Brand
	accent theme.Tones
	links  links
}

func (f frame) page(r *web.Request) page {
	out := base(r)
	out.Brand, out.Favicon = f.brand, f.brand.Favicon
	out.Accent, out.Styles, out.Fonts = f.accent, f.links.styles, f.links.fonts

	return out
}

func (p *Panel[U]) frame() frame {
	return frame{brand: p.cfg.Brand, accent: p.accent, links: p.links}
}

// pageSettings is what the page tells the interface.
type pageSettings struct {
	Path     string            `json:"path"`
	APIBase  string            `json:"apiBase"`
	Brand    string            `json:"brand"`
	Logo     string            `json:"logo"`
	DarkLogo string            `json:"darkLogo"`
	Locale   string            `json:"locale"`
	Messages map[string]string `json:"messages"`
	SignIn   string            `json:"signIn"`
	SignOut  string            `json:"signOut"`
	// NoticeFor is in milliseconds, and 0 keeps a notice open.
	NoticeFor int64 `json:"noticeFor"`
}

// base is what a page takes from the request.
func base(r *web.Request) page {
	out := page{Dir: "ltr"}
	language, _, _ := strings.Cut(strings.ReplaceAll(lang.Locale(r), "_", "-"), "-")
	if slices.Contains([]string{"ar", "ckb", "dv", "fa", "he", "ps", "sd", "ug", "ur", "yi"}, language) {
		out.Dir = "rtl"
	}
	if chosen := readPreferences(r).Theme; chosen != "system" {
		out.Theme = chosen
	}

	return out
}

// No query strings: lazy chunks import the plain URL, which would load twice.
type links struct {
	script string
	styles []string
	fonts  []string
}

func linksTo(path string, entry assets.Entry) links {
	base := path + "/assets/"
	to := links{script: base + entry.Script}
	for _, style := range entry.Styles {
		to.styles = append(to.styles, base+style)
	}
	for _, font := range entry.Preload {
		to.fonts = append(to.fonts, base+font)
	}

	return to
}

func (p *Panel[U]) shell(r *web.Request) *web.Response {
	settings, err := json.Marshal(pageSettings{
		NoticeFor: p.cfg.Notices.stay().Milliseconds(),
		Path:      p.cfg.Path,
		APIBase:   p.cfg.Path + "/api/v1",
		Brand:     p.cfg.Brand.Name,
		Logo:      p.cfg.Brand.Logo,
		DarkLogo:  p.cfg.Brand.DarkLogo,
		Locale:    strings.ReplaceAll(lang.Locale(r), "_", "-"),
		Messages:  messages.For(r),
		SignIn:    p.gate.signInPath(r),
		SignOut:   p.gate.signOutPath(),
	})
	if err != nil {
		return web.Fail(err)
	}

	view := p.frame().page(r)
	view.Title, view.Config = p.cfg.Brand.Name, string(settings)
	view.Script = p.links.script

	return web.View("wheelhouse::shell", view)
}
