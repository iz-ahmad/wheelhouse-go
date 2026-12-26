package source

import (
	"fmt"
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

// Model is a struct that looks like a model.
type Model struct {
	Name, File string
	// Table is what TableName returns, when it is a plain string.
	Table string
	// Computed says that TableName is anything else.
	Computed bool
}

// Models returns the exported structs with an ID field in a directory, in the
// order of their files and declarations.
func Models(dir string) ([]Model, error) {
	// A link that leads out of the directory is refused.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	files, err := fs.Glob(root.FS(), "*.go")
	if err != nil {
		return nil, err
	}
	var out []Model
	tables := map[string]*ast.FuncDecl{}
	for _, base := range files {
		if strings.HasSuffix(base, "_test.go") {
			continue
		}
		name := filepath.Join(dir, base)
		src, err := root.ReadFile(base)
		if err != nil {
			return nil, err
		}
		tree, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			return nil, fmt.Errorf("wheelhouse: %w", err)
		}
		f := &file{tree: tree}
		for _, spec := range f.types() {
			t, ok := spec.Type.(*ast.StructType)
			if ok && spec.Name.IsExported() && spec.TypeParams == nil && hasID(t) {
				out = append(out, Model{Name: spec.Name.Name, File: name})
			}
		}
		for _, decl := range tree.Decls {
			method, ok := decl.(*ast.FuncDecl)
			if ok && method.Name.Name == "TableName" && method.Recv != nil && len(method.Recv.List) == 1 {
				receiver := method.Recv.List[0].Type
				if pointer, ok := receiver.(*ast.StarExpr); ok {
					receiver = pointer.X
				}
				if ident, ok := receiver.(*ast.Ident); ok {
					tables[ident.Name] = method
				}
			}
		}
	}
	for i := range out {
		if method, ok := tables[out[i].Name]; ok {
			out[i].Table, out[i].Computed = returnedString(method)
		}
	}

	return out, nil
}

func hasID(t *ast.StructType) bool {
	return slices.ContainsFunc(t.Fields.List, func(field *ast.Field) bool {
		return slices.ContainsFunc(field.Names, func(name *ast.Ident) bool { return name.Name == "ID" })
	})
}

// returnedString reads a method that only returns a string literal.
func returnedString(method *ast.FuncDecl) (value string, computed bool) {
	if method.Body != nil && len(method.Body.List) == 1 {
		if statement, ok := method.Body.List[0].(*ast.ReturnStmt); ok && len(statement.Results) == 1 {
			if literal, ok := statement.Results[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if text, err := strconv.Unquote(literal.Value); err == nil {
					return text, false
				}
			}
		}
	}

	return "", true
}
