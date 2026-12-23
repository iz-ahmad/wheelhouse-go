package assets_test

import (
	"net/http"
	"strings"
	"testing"
)

// Whatever the path and Accept-Encoding, only the build's asset files are ever
// served.
func FuzzServe(f *testing.F) {
	for _, seed := range []string{"main-1a.js", "../manifest.json", "..%2fmanifest.json", "%2e%2e/manifest.json", "main-1a.js.map", "a//b", "%00", "é"} {
		f.Add(seed, "gzip, br")
	}
	f.Add("main-1a.css", "br;q=0, *;q=1, gzip;q=x, ,;")

	app := newApplication(f)
	allowed := map[string]bool{}
	for name, file := range build() {
		if strings.HasPrefix(name, "assets/") && !strings.HasSuffix(name, ".map") {
			allowed[string(file.Data)] = true
		}
	}

	f.Fuzz(func(t *testing.T, path, acceptEncoding string) {
		r, err := http.NewRequest(http.MethodGet, "http://example.com/panel/assets/"+path, nil)
		if err != nil {
			t.Skip()
		}
		r.Header.Set("Accept-Encoding", acceptEncoding)

		rec := request(app, r)

		if rec.Code == http.StatusOK && strings.HasPrefix(r.URL.Path, "/panel/assets/") && !allowed[rec.Body.String()] {
			t.Errorf("%q served %q", path, rec.Body.String())
		}
	})
}
