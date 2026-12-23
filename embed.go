package wheelhouse

import (
	"embed"
	"io/fs"

	"github.com/iz-ahmad/wheelhouse-go/internal/assets"
)

// dist is the interface as built from ui/, and views are the pages around it.
var (
	//go:embed all:dist
	dist embed.FS
	//go:embed views
	views embed.FS
)

// entry is the source file the interface starts from, as the build's manifest
// names it.
const entry = "src/main.tsx"

// embedded opens the built interface and the views.
func embedded() (*assets.Files, fs.FS, error) {
	build, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, nil, err
	}
	files, err := assets.New(build, entry)
	if err != nil {
		return nil, nil, err
	}
	pages, err := fs.Sub(views, "views")

	return files, pages, err
}
