package source

import (
	"go/ast"
	"go/scanner"
	"go/token"
)

// holds reports whether a list has an element written as entry.
func (f *file) holds(list *ast.CompositeLit, entry string) bool {
	for _, element := range list.Elts {
		if f.text(element.Pos(), element.End()) == entry {
			return true
		}
	}

	return false
}

// add appends entry to a list literal.
func (f *file) add(list *ast.CompositeLit, entry string) ([]byte, error) {
	if f.holds(list, entry) {
		return f.unchanged(), nil
	}
	oneLine := f.line(list.Lbrace) == f.line(list.Rbrace)

	var splices []splice
	if n := len(list.Elts); n > 0 {
		last := list.Elts[n-1]
		if !f.comma(last.End(), list.Rbrace) {
			at := f.offset(last.End())
			splices = append(splices, splice{at, at, ","})
		}
	}
	if oneLine {
		at, text := f.offset(list.Rbrace), entry
		if len(list.Elts) > 0 {
			text = " " + entry
		}
		splices = append(splices, splice{at, at, text})
	} else {
		splices = append(splices, f.before(list.Rbrace, entry+","))
	}

	return f.apply(splices...)
}

// comma reports whether a comma comes between from and to, outside comments.
func (f *file) comma(from, to token.Pos) bool {
	between := f.src[f.offset(from):f.offset(to)]
	set := token.NewFileSet()
	var scan scanner.Scanner
	scan.Init(set.AddFile("", set.Base(), len(between)), between, nil, 0)
	for {
		switch _, tok, _ := scan.Scan(); tok {
		case token.EOF:
			return false
		case token.COMMA:
			return true
		}
	}
}

// literals returns the composite literals whose type is kind.
func (f *file) literals(kind func(ast.Expr) bool) []*ast.CompositeLit {
	var out []*ast.CompositeLit
	ast.Inspect(f.tree, func(node ast.Node) bool {
		if literal, ok := node.(*ast.CompositeLit); ok && literal.Type != nil && kind(literal.Type) {
			out = append(out, literal)
		}

		return true
	})

	return out
}

// named reports whether an expression is pkg.name.
func named(expr ast.Expr, pkg, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != name {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)

	return ok && ident.Name == pkg
}
