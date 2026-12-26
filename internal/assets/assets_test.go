package assets_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"github.com/iz-ahmad/wheelhouse-go/internal/assets"
)

const manifest = `{
  "src/main.tsx": {"file": "assets/main-1a.js", "src": "src/main.tsx", "isEntry": true,
    "css": ["assets/main-1a.css"], "imports": ["_vendor-2b.js"], "dynamicImports": ["src/Status.tsx"]},
  "_vendor-2b.js": {"file": "assets/vendor-2b.js", "css": ["assets/vendor-2b.css"]},
  "fonts/text.woff2": {"file": "assets/font-5e.woff2", "src": "fonts/text.woff2"},
  "src/Status.tsx": {"file": "assets/status-3c.js", "src": "src/Status.tsx", "isDynamicEntry": true,
    "imports": ["src/main.tsx"]}
}`

// The .br and .gz files aren't really compressed.
func build() fstest.MapFS {
	files := fstest.MapFS{"manifest.json": {Data: []byte(manifest)}}
	for _, name := range []string{
		"main-1a.js", "main-1a.css", "vendor-2b.js", "vendor-2b.css", "status-3c.js", "logo-4d.svg",
	} {
		files["assets/"+name] = &fstest.MapFile{Data: []byte("raw " + name)}
		files["assets/"+name+".br"] = &fstest.MapFile{Data: []byte("br " + name)}
		files["assets/"+name+".gz"] = &fstest.MapFile{Data: []byte("gz " + name)}
	}
	files["assets/font-5e.woff2"] = &fstest.MapFile{Data: []byte("raw font-5e.woff2")}
	files["assets/chunks/nested-6f.js"] = &fstest.MapFile{Data: []byte("raw nested-6f.js")}
	files["assets/main-1a.js.map"] = &fstest.MapFile{Data: []byte("the source map")}

	return files
}

type routes struct{ files *assets.Files }

func (p routes) Register(app *laravel.Registrar) error {
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Get("/panel/assets/{file...}", p.files.Serve)
	})

	return nil
}

func files(t testing.TB) *assets.Files {
	t.Helper()

	f, err := assets.New(build(), "src/main.tsx")
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func client(t *testing.T) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{routes{files(t)}}})
}

func TestTheEntryNamesItsScriptAndEveryStylesheet(t *testing.T) {
	t.Parallel()

	entry := files(t).Entry()

	if entry.Script != "main-1a.js" {
		t.Errorf("got script %q", entry.Script)
	}
	if want := []string{"main-1a.css", "vendor-2b.css"}; !slices.Equal(entry.Styles, want) {
		t.Errorf("got styles %v, want %v", entry.Styles, want)
	}
}

func TestTheEntryNamesWhatToPreload(t *testing.T) {
	t.Parallel()

	f, err := assets.New(build(), "src/main.tsx", "fonts/text.woff2")
	if err != nil {
		t.Fatal(err)
	}

	if got, want := f.Entry().Preload, []string{"font-5e.woff2"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAPreloadTheBuildLacksIsAnError(t *testing.T) {
	t.Parallel()

	_, err := assets.New(build(), "src/main.tsx", "fonts/gone.woff2")

	if want := `assets: manifest.json has no "fonts/gone.woff2" to preload: rebuild the interface`; err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestTheEncodingTheBrowserAcceptsIsServed(t *testing.T) {
	t.Parallel()

	app := client(t)

	for header, want := range map[string]string{
		"gzip, br":                "br",
		"gzip, deflate, br, zstd": "br",
		"br;q=0, gzip":            "gzip",
		"br;q=0.1, gzip;q=1":      "gzip",
		"BR":                      "br",
		"*":                       "br",
		"*;q=0, gzip":             "gzip",
		"identity":                "",
		"*;q=0, identity":         "",
		"br;q=0, gzip;q=0":        "",
		"br;q=nonsense":           "",
		"":                        "",
	} {
		c := app
		if header != "" {
			c = app.WithHeader("Accept-Encoding", header)
		}
		res := c.Get("/panel/assets/main-1a.js")

		prefix := map[string]string{"br": "br ", "gzip": "gz ", "": "raw "}[want]
		if res.Status != http.StatusOK || res.Header.Get("Content-Encoding") != want || res.Body != prefix+"main-1a.js" {
			t.Errorf("Accept-Encoding %q: got %d, Content-Encoding %q, body %q", header, res.Status, res.Header.Get("Content-Encoding"), res.Body)
		}
	}
}

func TestAnAssetIsCachedForAYearAndSetsNoCookie(t *testing.T) {
	t.Parallel()

	app := client(t)
	etags := map[string]bool{}

	for _, encoding := range []string{"br", "gzip", "identity"} {
		res := app.WithHeader("Accept-Encoding", encoding).Get("/panel/assets/main-1a.js")

		res.AssertOK().
			AssertHeader("Cache-Control", "public, max-age=31536000, immutable").
			AssertHeader("Vary", "Accept-Encoding").
			AssertHeader("X-Content-Type-Options", "nosniff").
			AssertHeaderMissing("Set-Cookie")
		etag := res.Header.Get("ETag")
		if etag == "" || etags[etag] {
			t.Errorf("%s: ETag %q isn't this encoding's own", encoding, etag)
		}
		etags[etag] = true

		again := app.WithHeader("Accept-Encoding", encoding).WithHeader("If-None-Match", etag).Get("/panel/assets/main-1a.js")
		again.AssertNotModified()
		if len(again.Body) != 0 {
			t.Errorf("%s: a 304 has a body %q", encoding, again.Body)
		}

		head := app.WithHeader("Accept-Encoding", encoding).Head("/panel/assets/main-1a.js")
		head.AssertOK().AssertHeader("ETag", etag)
		if len(head.Body) != 0 {
			t.Errorf("%s: HEAD has a body %q", encoding, head.Body)
		}
	}
}

func TestContentTypesDoNotDependOnTheMachine(t *testing.T) {
	t.Parallel()

	app := client(t)

	for name, want := range map[string]string{
		"main-1a.js":    "text/javascript; charset=utf-8",
		"main-1a.css":   "text/css; charset=utf-8",
		"font-5e.woff2": "font/woff2",
		"logo-4d.svg":   "image/svg+xml",
	} {
		app.Get("/panel/assets/"+name).AssertOK().AssertHeader("Content-Type", want)
	}

	app.Get("/panel/assets/chunks/nested-6f.js").AssertOK()

	app.WithHeader("Accept-Encoding", "br").Get("/panel/assets/font-5e.woff2").
		AssertOK().AssertHeaderMissing("Content-Encoding")
}

func TestAMissingFileIsNotCached(t *testing.T) {
	t.Parallel()

	client(t).Get("/panel/assets/missing.js").AssertNotFound().AssertHeader("Cache-Control", "no-store")
}

func TestNothingElseIsServed(t *testing.T) {
	t.Parallel()

	app := client(t).WithoutRedirects()

	for _, path := range []string{
		"manifest.json", "main-1a.js.map", "main-1a.js.br", "main-1a.js.gz",
		"../manifest.json", "%2e%2e/manifest.json", "..%2fmanifest.json", "%2e%2e%2fmanifest.json",
		"", "chunks", "chunks/", "missing.js",
	} {
		res := app.WithHeader("Accept-Encoding", "br").Get("/panel/assets/" + path)

		if res.Status < 300 || strings.Contains(res.Header.Get("Cache-Control"), "immutable") ||
			strings.Contains(res.Body, "isEntry") || strings.Contains(res.Body, "source map") {
			t.Errorf("%q: got %d, Cache-Control %q", path, res.Status, res.Header.Get("Cache-Control"))
		}
	}
}

func TestABrokenBuildIsRefused(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		change func(fstest.MapFS)
		want   string
	}{
		"no manifest":       {func(f fstest.MapFS) { delete(f, "manifest.json") }, "manifest.json"},
		"a broken manifest": {func(f fstest.MapFS) { f["manifest.json"] = &fstest.MapFile{Data: []byte("{")} }, "manifest.json"},
		"no entry":          {func(f fstest.MapFS) { f["manifest.json"] = &fstest.MapFile{Data: []byte("{}")} }, "src/main.tsx"},
		"no script":         {func(f fstest.MapFS) { delete(f, "assets/main-1a.js") }, "main-1a.js"},
		"no stylesheet":     {func(f fstest.MapFS) { delete(f, "assets/vendor-2b.css") }, "vendor-2b.css"},
		"an unknown type":   {func(f fstest.MapFS) { f["assets/x.exe"] = &fstest.MapFile{} }, "x.exe"},
	} {
		files := build()
		tt.change(files)

		_, err := assets.New(files, "src/main.tsx")
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v, want an error naming %s", name, err, tt.want)
		}
	}
}

func newApplication(t testing.TB) http.Handler {
	t.Helper()

	app, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{routes{files(t)}},
	})
	if err != nil {
		t.Fatal(err)
	}

	return app
}

func request(app http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, r)

	return rec
}

func TestTheCommittedBuildLoads(t *testing.T) {
	t.Parallel()

	if _, err := assets.New(os.DirFS("../../dist"), "src/main.tsx"); err != nil {
		t.Fatal(err)
	}
}
