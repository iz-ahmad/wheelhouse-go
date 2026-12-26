package source

import (
	"go/ast"
	"maps"
	"slices"
)

// Packages is the package each of a directory's files is in.
func Packages(dir string) (map[string]string, error) {
	files, err := trees(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for path, tree := range files {
		out[path] = tree.Name.Name
	}

	return out, nil
}

// Declaring is the file in a directory that declares name at package level.
func Declaring(dir, name string) (string, bool, error) {
	files, err := trees(dir)
	if err != nil {
		return "", false, err
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		for _, decl := range files[path].Decls {
			if declares(decl, name) {
				return path, true, nil
			}
		}
	}

	return "", false, nil
}

func declares(decl ast.Decl, name string) bool {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Recv == nil && d.Name.Name == name
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if s.Name.Name == name {
					return true
				}
			case *ast.ValueSpec:
				if slices.ContainsFunc(s.Names, func(n *ast.Ident) bool { return n.Name == name }) {
					return true
				}
			}
		}
	}

	return false
}

// Mentions reports whether a directory's files use a function by its name,
// other than to declare it.
func Mentions(dir, name string) (bool, error) {
	files, err := trees(dir)
	if err != nil {
		return false, err
	}
	found := false
	for _, tree := range files {
		ast.Inspect(tree, func(node ast.Node) bool {
			if fn, ok := node.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				ast.Inspect(fn.Body, func(inner ast.Node) bool {
					ident, ok := inner.(*ast.Ident)
					found = found || ok && ident.Name == name

					return !found
				})

				return false
			}
			ident, ok := node.(*ast.Ident)
			found = found || ok && ident.Name == name

			return !found
		})
	}

	return found, nil
}

// Embeds reports whether a directory declares name as the resource of model: a
// struct that embeds resource.Base or resource.Derived of it.
func Embeds(dir, name, model string) (bool, error) {
	files, err := trees(dir)
	if err != nil {
		return false, err
	}
	for _, tree := range files {
		for _, spec := range (&file{tree: tree}).types() {
			declared, ok := spec.Type.(*ast.StructType)
			if !ok || spec.Name.Name != name {
				continue
			}

			return slices.ContainsFunc(declared.Fields.List, func(field *ast.Field) bool {
				embedded, ok := field.Type.(*ast.IndexExpr)
				if !ok || len(field.Names) > 0 {
					return false
				}
				_, base := typeName(embedded.X)
				_, of := typeName(embedded.Index)

				return (base == "Base" || base == "Derived") && of == model
			}), nil
		}
	}

	return false, nil
}
