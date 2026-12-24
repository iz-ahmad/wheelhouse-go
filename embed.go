package wheelhouse

import (
	"embed"
	"io/fs"

	"github.com/iz-ahmad/wheelhouse-go/internal/assets"
)

var (
	//go:embed all:dist
	dist embed.FS
	//go:embed views
	views embed.FS
)

const entry = "src/main.tsx"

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
