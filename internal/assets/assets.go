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

// contentTypes are fixed, so that what a file is served as doesn't depend on
// the MIME types the server's machine knows.
var contentTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
}

// suffixes are the compressed encodings, in the order they are preferred, with
// the suffix of the file that holds each.
var suffixes = []struct{ encoding, suffix, etag string }{
	{"br", ".br", "-br"},
	{"gzip", ".gz", "-gz"},
}

// Entry is what a page loads to start the interface, as file names below
// assets/.
type Entry struct {
	Script string
	Styles []string
}

// Files are a build's asset files, held in memory.
type Files struct {
	entry Entry
	files map[string]file
}

type file struct {
	contentType string
	// bodies are by content encoding; "" is the file as it is.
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

// New reads a build. entry is the manifest's name for the script that starts
// the interface, such as "src/main.tsx".
func New(build fs.FS, entry string) (*Files, error) {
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

	return f, nil
}

// Entry is what starts the interface.
func (f *Files) Entry() Entry {
	return Entry{Script: f.entry.Script, Styles: slices.Clone(f.entry.Styles)}
}

// read holds every file below assets/ that may be served. Source maps never
// are, and compressed copies are only served in place of their file.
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

// name turns a manifest's path into a file name below assets/.
func (f *Files) name(manifestPath string) (string, error) {
	name := strings.TrimPrefix(manifestPath, directory+"/")
	if _, ok := f.files[name]; !ok {
		return "", fmt.Errorf("assets: %s names %s, which the build doesn't have", manifestName, manifestPath)
	}

	return name, nil
}

// styles are the stylesheets of a chunk and of everything it imports.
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

// Serve answers with the file named by the route's {file...} wildcard. Every
// file's name holds a hash of its contents, so browsers keep it for a year.
func (f *Files) Serve(r *web.Request) *web.Response {
	found, ok := f.files[r.PathValue("file")]
	if !ok {
		// A file asked of an instance that doesn't have it yet must be asked
		// again, not remembered as missing.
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

// negotiate picks the compressed encoding to send from an Accept-Encoding
// header, or "" to send the file as it is. An encoding the browser refuses with
// q=0 is never picked.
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
