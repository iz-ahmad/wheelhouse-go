package source

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// AddImports adds what the file doesn't import yet. An import joins the group
// of its own kind: module's packages together, and third parties before them.
func AddImports(name string, src []byte, module string, imports ...Import) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	have := map[string]string{}
	taken := map[string]string{}
	for _, spec := range f.tree.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		alias := ""
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		have[importPath] = alias
		taken[known(alias, importPath)] = importPath
	}

	var missing []Import
	var manual []string
	for _, i := range imports {
		if alias, ok := have[i.Path]; ok {
			if alias != i.Name && known(alias, i.Path) != known(i.Name, i.Path) {
				manual = append(manual, i.spec())
			}
			continue
		}
		if _, ok := taken[known(i.Name, i.Path)]; ok {
			manual = append(manual, i.spec())
			continue
		}
		missing = append(missing, i)
	}
	if len(manual) > 0 {
		return nil, &ManualError{File: name, Why: "its imports already use those names", Lines: strings.Join(manual, "\n")}
	}
	out := f.unchanged()
	// One at a time, because each may make the group the next one joins.
	for _, i := range missing {
		next, err := parse(name, out)
		if err != nil {
			return nil, err
		}
		if out, err = next.addImport(module, i); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// kind says which imports belong together.
func kind(module, importPath string) string {
	parts := strings.Split(importPath, "/")
	switch {
	case importPath == module || strings.HasPrefix(importPath, module+"/"):
		return "own"
	case !strings.Contains(parts[0], "."):
		return "standard"
	case slices.Contains([]string{"github.com", "gitlab.com", "bitbucket.org"}, parts[0]) && len(parts) > 1:
		return parts[0] + "/" + parts[1]
	default:
		return parts[0]
	}
}

func (f *file) addImport(module string, i Import) ([]byte, error) {
	var decl *ast.GenDecl
	for _, d := range f.tree.Decls {
		if general, ok := d.(*ast.GenDecl); ok && general.Tok == token.IMPORT {
			decl = general

			break
		}
	}
	switch {
	case decl == nil:
		at := f.offset(f.tree.Name.End())

		return f.apply(splice{at, at, "\n\nimport " + i.spec()})
	case !decl.Lparen.IsValid():
		old := decl.Specs[0].(*ast.ImportSpec)
		first, second := f.text(old.Pos(), old.End()), i.spec()
		oldPath := strings.Trim(old.Path.Value, `"`)
		apart := "\n"
		if kind(module, oldPath) != kind(module, i.Path) {
			apart = "\n\n"
			if kind(module, oldPath) == "own" {
				first, second = second, first
			}
		}

		return f.apply(splice{f.offset(decl.Pos()), f.offset(decl.End()), "import (\n" + first + apart + second + "\n)"})
	}

	want := kind(module, i.Path)
	var last, own *ast.ImportSpec
	for _, spec := range decl.Specs {
		s := spec.(*ast.ImportSpec)
		switch kind(module, strings.Trim(s.Path.Value, `"`)) {
		case want:
			last = s
		case "own":
			if own == nil {
				own = s
			}
		}
	}
	switch {
	case last != nil:
		// After the line it ends, with any comment on it.
		at := f.offset(last.End())
		if end := strings.IndexByte(string(f.src[at:]), '\n'); end >= 0 {
			at += end
		}

		return f.apply(splice{at, at, "\n" + i.spec()})
	case own != nil && want != "own":
		start := own.Pos()
		if own.Doc != nil {
			start = own.Doc.Pos()
		}
		at, _ := f.lineStart(start)

		return f.apply(splice{at, at, i.spec() + "\n\n"})
	default:
		return f.apply(f.before(decl.Rparen, "\n"+i.spec()))
	}
}
