package source

import (
	"go/ast"
	"go/token"
	"path"
	"strings"
)

// AddPackage adds entry to the Packages of the laravel.Options the application
// returns.
func AddPackage(name string, src []byte, entry string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	laravel := f.alias("go.laravel.com", "laravel")
	manual := &ManualError{File: name, Lines: "Packages: []" + laravel + ".Package{" + entry + "},"}

	options := f.literals(func(t ast.Expr) bool { return named(t, laravel, "Options") })
	if len(options) != 1 || !f.returned(options[0]) {
		manual.Why = "it has no single " + laravel + ".Options{…} that is returned as it is written"

		return nil, manual
	}
	for _, element := range options[0].Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "Packages" {
			list, ok := pair.Value.(*ast.CompositeLit)
			if !ok {
				manual.Why = "Packages isn't a list written out"
				manual.Lines = entry

				return nil, manual
			}

			return f.add(list, entry)
		}
	}
	at := f.offset(options[0].Lbrace) + 1
	text := "\n" + manual.Lines
	if f.line(options[0].Lbrace) == f.line(options[0].Rbrace) && len(options[0].Elts) > 0 {
		text = manual.Lines + " "
	}

	return f.apply(splice{at, at, text})
}

// returned reports whether a literal is what a return statement returns.
func (f *file) returned(literal *ast.CompositeLit) bool {
	found := false
	ast.Inspect(f.tree, func(node ast.Node) bool {
		if statement, ok := node.(*ast.ReturnStmt); ok {
			for _, result := range statement.Results {
				found = found || result == literal
			}
		}

		return !found
	})

	return found
}

// alias is the name a file knows an import by.
func (f *file) alias(importPath, otherwise string) string {
	for _, spec := range f.tree.Imports {
		if strings.Trim(spec.Path.Value, `"`) == importPath && spec.Name != nil {
			return spec.Name.Name
		}
	}

	return otherwise
}

func resources(t ast.Expr) bool {
	array, ok := t.(*ast.ArrayType)

	return ok && array.Len == nil && named(array.Elt, "resource", "Resource")
}

// resourceList is the one []resource.Resource written out in a file.
func (f *file) resourceList(lines string) (*ast.CompositeLit, error) {
	lists := f.literals(resources)
	if len(lists) != 1 {
		return nil, &ManualError{File: f.name, Why: "it has no single []resource.Resource{…}", Lines: lines}
	}

	return lists[0], nil
}

// AddResource adds entry to the list of resources.
func AddResource(name string, src []byte, entry string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	list, err := f.resourceList(entry + ",")
	if err != nil {
		return nil, err
	}

	return f.add(list, entry)
}

// ReplaceResource puts entry in place of resource.Of[model]() and what is
// chained to it.
func ReplaceResource(name string, src []byte, model, entry string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	list, err := f.resourceList(entry + ",")
	if err != nil {
		return nil, err
	}
	for _, element := range list.Elts {
		if of(element) == model {
			return f.apply(splice{f.offset(element.Pos()), f.offset(element.End()), entry})
		}
	}
	if f.holds(list, entry) {
		return f.unchanged(), nil
	}

	return nil, &ManualError{File: name, Why: "its list has no resource.Of[…]() of " + model, Lines: entry + ","}
}

// of is the model of resource.Of[models.X]() and the calls chained to it, or "".
func of(expr ast.Expr) string {
	for {
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return ""
		}
		switch function := call.Fun.(type) {
		case *ast.SelectorExpr:
			expr = function.X
		case *ast.IndexExpr:
			if !named(function.X, "resource", "Of") {
				return ""
			}
			_, name := typeName(function.Index)

			return name
		default:
			return ""
		}
	}
}

// typeName splits models.User, or User.
func typeName(expr ast.Expr) (pkg, name string) {
	switch t := expr.(type) {
	case *ast.Ident:
		return "", t.Name
	case *ast.SelectorExpr:
		if ident, ok := t.X.(*ast.Ident); ok {
			return ident.Name, t.Sel.Name
		}
	}

	return "", ""
}

// AddField adds a field, written as field, to a struct that has none of its
// name.
func AddField(name string, src []byte, structName, field string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	fields, closing := f.structOf(structName)
	if fields == nil {
		return nil, &ManualError{File: name, Why: "it has no struct named " + structName, Lines: field}
	}
	want, _, _ := strings.Cut(field, " ")
	for _, existing := range fields.List {
		for _, ident := range existing.Names {
			if ident.Name == want {
				return f.unchanged(), nil
			}
		}
	}
	splices := []splice{f.before(closing, field)}
	if f.line(fields.Opening) == f.line(closing) {
		at := f.offset(fields.Opening) + 1
		splices = append([]splice{{at, at, "\n"}}, splices...)
	}

	return f.apply(splices...)
}

func (f *file) structOf(name string) (*ast.FieldList, token.Pos) {
	for _, spec := range f.types() {
		if t, ok := spec.Type.(*ast.StructType); ok && spec.Name.Name == name {
			return t.Fields, t.Fields.Closing
		}
	}

	return nil, token.NoPos
}

// types are the file's top-level type declarations.
func (f *file) types() []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, decl := range f.tree.Decls {
		if general, ok := decl.(*ast.GenDecl); ok && general.Tok == token.TYPE {
			for _, spec := range general.Specs {
				out = append(out, spec.(*ast.TypeSpec))
			}
		}
	}

	return out
}

// AddToAll adds entry to the list in var All.
func AddToAll(name string, src []byte, entry string) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	for _, decl := range f.tree.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.VAR {
			continue
		}
		for _, spec := range general.Specs {
			value := spec.(*ast.ValueSpec)
			if len(value.Names) != 1 || value.Names[0].Name != "All" || len(value.Values) != 1 {
				continue
			}
			if list, ok := value.Values[0].(*ast.CompositeLit); ok {
				return f.add(list, entry)
			}
		}
	}

	return nil, &ManualError{File: name, Why: "it has no var All written out as a list", Lines: entry + ","}
}

// SessionUser is U of auth.Session[U], the type that signs in by session. It
// isn't ok when there is none, or more than one.
func SessionUser(src []byte) (pkg, name string, ok bool) {
	f, err := parse("", src)
	if err != nil {
		return "", "", false
	}
	found := map[[2]string]bool{}
	ast.Inspect(f.tree, func(node ast.Node) bool {
		if index, is := node.(*ast.IndexExpr); is && named(index.X, "auth", "Session") {
			if p, n := typeName(index.Index); n != "" {
				found[[2]string{p, n}] = true
			}
		}

		return true
	})
	if len(found) != 1 {
		return "", "", false
	}
	for user := range found {
		pkg, name = user[0], user[1]
	}

	return pkg, name, true
}

// Import is one import. Name is "" for the package's own.
type Import struct{ Name, Path string }

func (i Import) spec() string {
	if i.Name == "" {
		return `"` + i.Path + `"`
	}

	return i.Name + ` "` + i.Path + `"`
}

// known is the name the file would use the import by. A module's root has no
// name to read from its path, so only its alias counts.
func known(name, importPath string) string {
	if name != "" {
		return name
	}

	return path.Base(importPath)
}
