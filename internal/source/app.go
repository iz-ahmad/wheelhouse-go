package source

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
)

var moduleLine = regexp.MustCompile(`(?m)^module[ \t]+"?([^\s"]+)`)

// ModulePath is the module a go.mod declares, or "".
func ModulePath(gomod []byte) string {
	if found := moduleLine.FindSubmatch(gomod); found != nil {
		return string(found[1])
	}

	return ""
}

// Requires reports whether a go.mod requires a module.
func Requires(gomod []byte, module string) bool {
	return regexp.MustCompile(`(?m)^(require)?[ \t]+` + regexp.QuoteMeta(module) + `[ \t]+v`).Match(gomod)
}

// Fields are the fields of a struct and their types as written.
func Fields(src []byte, structName string) (map[string]string, error) {
	f, err := parse("", src)
	if err != nil {
		return nil, err
	}
	list, _ := f.structOf(structName)
	out := map[string]string{}
	if list == nil {
		return out, nil
	}
	for _, field := range list.List {
		for _, name := range field.Names {
			out[name.Name] = f.text(field.Type.Pos(), field.Type.End())
		}
	}

	return out, nil
}

// Refers reports whether a file uses name of the package at importPath, whose
// own name is pkg.
func Refers(fileName string, src []byte, importPath, pkg, name string) bool {
	f, err := parse(fileName, src)
	if err != nil {
		return false
	}
	for _, spec := range f.tree.Imports {
		if value, err := strconv.Unquote(spec.Path.Value); err != nil || value != importPath {
			continue
		}
		used := pkg
		if spec.Name != nil {
			used = spec.Name.Name
		}
		found := false
		ast.Inspect(f.tree, func(node ast.Node) bool {
			selector, ok := node.(ast.Expr)
			if index, is := selector.(*ast.IndexExpr); ok && is {
				selector = index.X
			}
			found = found || ok && named(selector, used, name)

			return !found
		})

		return found
	}

	return false
}

// SwapDriver puts one database driver in place of another, and reports whether
// the file had the first.
func SwapDriver(fileName string, src []byte, module, from, to string) ([]byte, bool, error) {
	f, err := parse(fileName, src)
	if err != nil {
		return nil, false, err
	}
	old, driver := f.alias(from, known("", from)), known("", to)
	var splices []splice
	ast.Inspect(f.tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok && named(selector, old, "Driver") {
			splices = append(splices, splice{f.offset(selector.X.Pos()), f.offset(selector.X.End()), driver})
		}

		return true
	})
	if len(splices) == 0 || !f.imports(from) {
		return src, false, nil
	}
	out, err := f.apply(splices...)
	if err != nil {
		return nil, false, err
	}
	if out, err = DropImport(fileName, out, from); err != nil {
		return nil, false, err
	}
	out, err = AddImports(fileName, out, module, Import{Path: to})

	return out, true, err
}

func (f *file) imports(importPath string) bool {
	for _, decl := range f.tree.Decls {
		if general, ok := decl.(*ast.GenDecl); ok && general.Tok == token.IMPORT {
			for _, spec := range general.Specs {
				if value, err := strconv.Unquote(spec.(*ast.ImportSpec).Path.Value); err == nil && value == importPath {
					return true
				}
			}
		}
	}

	return false
}
