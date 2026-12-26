// Package assets serves the panel's built interface: a Vite build with its
// manifest and precompressed copies of its files.
package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"
)

const (
	manifestName = "manifest.json"
	directory    = "assets"
)

// Fixed, so that types don't depend on the server's MIME table.
var contentTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
}

// In order of preference.
var suffixes = []struct{ encoding, suffix, etag string }{
	{"br", ".br", "-br"},
	{"gzip", ".gz", "-gz"},
}

type Entry struct {
	Script string
	Styles []string
	// Preload holds what the page fetches before a stylesheet asks for it.
	Preload []string
}

type Files struct {
	entry Entry
	files map[string]file
}

type file struct {
	contentType string
	// Keyed by content encoding; "" is uncompressed.
	bodies map[string]body
}

type body struct {
	data []byte
	etag string
}

type chunk struct {
	File    string   `json:"file"`
	CSS     []string `json:"css"`
	Imports []string `json:"imports"`
}

// New reads a build. entry and preload are manifest names, such as "src/main.tsx".
func New(build fs.FS, entry string, preload ...string) (*Files, error) {
	data, err := fs.ReadFile(build, manifestName)
	if err != nil {
		return nil, fmt.Errorf("assets: the build has no %s: %w", manifestName, err)
	}
	var manifest map[string]chunk
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("assets: %s can't be read: %w", manifestName, err)
	}
	start, ok := manifest[entry]
	if !ok {
		return nil, fmt.Errorf("assets: %s has no entry %q: rebuild the interface", manifestName, entry)
	}

	f := &Files{files: map[string]file{}}
	if err := f.read(build); err != nil {
		return nil, err
	}

	f.entry.Script, err = f.name(start.File)
	if err != nil {
		return nil, err
	}
	for _, style := range styles(manifest, entry, map[string]bool{}) {
		name, err := f.name(style)
		if err != nil {
			return nil, err
		}
		f.entry.Styles = append(f.entry.Styles, name)
	}
	for _, source := range preload {
		found, ok := manifest[source]
		if !ok {
			return nil, fmt.Errorf("assets: %s has no %q to preload: rebuild the interface", manifestName, source)
		}
		name, err := f.name(found.File)
		if err != nil {
			return nil, err
		}
		f.entry.Preload = append(f.entry.Preload, name)
	}

	return f, nil
}

func (f *Files) Entry() Entry {
	return Entry{Script: f.entry.Script, Styles: slices.Clone(f.entry.Styles), Preload: slices.Clone(f.entry.Preload)}
}

// Source maps are never served.
func (f *Files) read(build fs.FS) error {
	return fs.WalkDir(build, directory, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		extension := path.Ext(name)
		if extension == ".br" || extension == ".gz" || extension == ".map" {
			return nil
		}
		contentType, ok := contentTypes[extension]
		if !ok {
			return fmt.Errorf("assets: %s has a type the panel doesn't serve", name)
		}

		data, err := fs.ReadFile(build, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		tag := hex.EncodeToString(sum[:12])
		found := file{contentType: contentType, bodies: map[string]body{"": {data, `"` + tag + `"`}}}

		for _, s := range suffixes {
			compressed, err := fs.ReadFile(build, name+s.suffix)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return err
			default:
				found.bodies[s.encoding] = body{compressed, `"` + tag + s.etag + `"`}
			}
		}
		f.files[strings.TrimPrefix(name, directory+"/")] = found

		return nil
	})
}

func (f *Files) name(manifestPath string) (string, error) {
	name := strings.TrimPrefix(manifestPath, directory+"/")
	if _, ok := f.files[name]; !ok {
		return "", fmt.Errorf("assets: %s names %s, which the build doesn't have", manifestName, manifestPath)
	}

	return name, nil
}

func styles(manifest map[string]chunk, name string, seen map[string]bool) []string {
	if seen[name] {
		return nil
	}
	seen[name] = true

	all := slices.Clone(manifest[name].CSS)
	for _, imported := range manifest[name].Imports {
		all = append(all, styles(manifest, imported, seen)...)
	}

	return all
}

// Files are hashed by name, so they are cached for a year.
func (f *Files) Serve(r *web.Request) *web.Response {
	found, ok := f.files[r.PathValue("file")]
	if !ok {
		// A rolling deploy must not leave a 404 in caches.
		return web.Abort(http.StatusNotFound).WithHeader("Cache-Control", "no-store")
	}

	encoding := negotiate(strings.Join(r.Header.Values("Accept-Encoding"), ","), found.bodies)
	content := found.bodies[encoding]

	return web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, hr *http.Request) {
		header := w.Header()
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
		header.Set("Content-Type", found.contentType)
		header.Set("ETag", content.etag)
		header.Set("Vary", "Accept-Encoding")
		header.Set("X-Content-Type-Options", "nosniff")
		if encoding != "" {
			header.Set("Content-Encoding", encoding)
		}
		http.ServeContent(w, hr, "", time.Time{}, bytes.NewReader(content.data))
	}))(r)
}

func negotiate(header string, bodies map[string]body) string {
	quality := map[string]float64{}
	for part := range strings.SplitSeq(header, ",") {
		name, parameter, _ := strings.Cut(part, ";")
		q := 1.0
		if key, value, ok := strings.Cut(parameter, "="); ok && strings.EqualFold(strings.TrimSpace(key), "q") {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				parsed = 0
			}
			q = parsed
		}
		quality[strings.ToLower(strings.TrimSpace(name))] = q
	}

	best, bestQuality := "", 0.0
	for _, s := range suffixes {
		if _, ok := bodies[s.encoding]; !ok {
			continue
		}
		q, named := quality[s.encoding]
		if !named {
			q = quality["*"]
		}
		if q > bestQuality {
			best, bestQuality = s.encoding, q
		}
	}

	return best
}
