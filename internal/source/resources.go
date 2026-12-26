package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// trees parses the Go files of a directory that aren't tests. A directory that
// isn't there has none.
func trees(dir string) (map[string]*ast.File, error) {
	root, err := os.OpenRoot(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	names, err := fs.Glob(root.FS(), "*.go")
	if err != nil {
		return nil, err
	}
	out := map[string]*ast.File{}
	for _, base := range names {
		if strings.HasSuffix(base, "_test.go") {
			continue
		}
		src, err := root.ReadFile(base)
		if err != nil {
			return nil, err
		}
		name := filepath.Join(dir, base)
		if out[name], err = parser.ParseFile(token.NewFileSet(), name, src, 0); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// FindType is the file in a directory that declares a type.
func FindType(dir, name string) (string, bool, error) {
	files, err := trees(dir)
	if err != nil {
		return "", false, err
	}
	for path, tree := range files {
		for _, spec := range (&file{tree: tree}).types() {
			if spec.Name.Name == name {
				return path, true, nil
			}
		}
	}

	return "", false, nil
}

// Methods are the names of the methods a directory's files declare on a type.
func Methods(dir, of string) (map[string]bool, error) {
	files, err := trees(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, tree := range files {
		for _, decl := range tree.Decls {
			method, ok := decl.(*ast.FuncDecl)
			if !ok || method.Recv == nil || len(method.Recv.List) != 1 {
				continue
			}
			receiver := method.Recv.List[0].Type
			if pointer, ok := receiver.(*ast.StarExpr); ok {
				receiver = pointer.X
			}
			if _, name := typeName(receiver); name == of {
				out[method.Name.Name] = true
			}
		}
	}

	return out, nil
}

// Append adds declarations at the end of a file.
func Append(name string, src []byte, code string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}

	return f.apply(splice{len(f.src), len(f.src), "\n" + code})
}

// Chain is the methods called on resource.Of[model]() in the file's list of
// resources, and whether the list has it.
func Chain(name string, src []byte, model string) (calls []string, found bool, err error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, false, err
	}
	for _, list := range f.literals(resources) {
		for _, element := range list.Elts {
			if of(element) != model {
				continue
			}
			calls = []string{}
			for expr := element; ; {
				call, ok := expr.(*ast.CallExpr)
				if !ok {
					break
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					break
				}
				calls = append(calls, selector.Sel.Name)
				expr = selector.X
			}
			slices.Reverse(calls)

			return calls, true, nil
		}
	}

	return nil, false, nil
}

// DropImport removes an import that nothing in the file uses any more.
func DropImport(name string, src []byte, importPath string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	for _, decl := range f.tree.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.IMPORT {
			continue
		}
		for _, spec := range general.Specs {
			i := spec.(*ast.ImportSpec)
			if value, err := strconv.Unquote(i.Path.Value); err != nil || value != importPath {
				continue
			}
			alias := ""
			if i.Name != nil {
				alias = i.Name.Name
			}
			if f.uses(known(alias, importPath)) {
				return f.unchanged(), nil
			}
			from, to := i.Pos(), i.End()
			if len(general.Specs) == 1 {
				from, to = general.Pos(), general.End()
			}
			start, _ := f.lineStart(from)
			end := f.offset(to)
			if newline := strings.IndexByte(string(f.src[end:]), '\n'); newline >= 0 {
				end += newline + 1
			}

			return f.apply(splice{start, end, ""})
		}
	}

	return f.unchanged(), nil
}

// uses reports whether the file selects anything from a name.
func (f *file) uses(name string) bool {
	found := false
	ast.Inspect(f.tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			ident, ok := selector.X.(*ast.Ident)
			found = found || ok && ident.Name == name
		}

		return !found
	})

	return found
}
