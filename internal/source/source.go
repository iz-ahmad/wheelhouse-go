// Package source reads and edits the Go source of an application. An edit
// inserts text where the parser says it belongs and formats the file, so that
// everything else stays as it was written.
package source

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
)

// ManualError is an edit that can't be made safely. Lines is what to add by
// hand.
type ManualError struct{ File, Why, Lines string }

func (e *ManualError) Error() string {
	return fmt.Sprintf("%s: %s. Add this yourself:\n\n%s\n", e.File, e.Why, e.Lines)
}

// file is one parsed file, with line feeds only.
type file struct {
	name string
	src  []byte
	set  *token.FileSet
	tree *ast.File
	crlf bool
}

func parse(name string, src []byte) (*file, error) {
	f := &file{name: name, src: src, set: token.NewFileSet(), crlf: bytes.Contains(src, []byte("\r\n"))}
	if f.crlf {
		f.src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	}
	tree, err := parser.ParseFile(f.set, name, f.src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: %w", err)
	}
	f.tree = tree

	return f, nil
}

func (f *file) offset(pos token.Pos) int { return f.set.Position(pos).Offset }

func (f *file) line(pos token.Pos) int { return f.set.Position(pos).Line }

func (f *file) text(from, to token.Pos) string { return string(f.src[f.offset(from):f.offset(to)]) }

// splice is text put in place of src[from:to].
type splice struct {
	from, to int
	text     string
}

// apply makes the splices, given in order of their place, and formats.
func (f *file) apply(splices ...splice) ([]byte, error) {
	var out bytes.Buffer
	at := 0
	for _, s := range splices {
		out.Write(f.src[at:s.from])
		out.WriteString(s.text)
		at = s.to
	}
	out.Write(f.src[at:])

	return f.finish(out.Bytes())
}

func (f *file) finish(src []byte) ([]byte, error) {
	formatted, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: %s can't be written: %w", f.name, err)
	}
	if f.crlf {
		formatted = bytes.ReplaceAll(formatted, []byte("\n"), []byte("\r\n"))
	}

	return formatted, nil
}

// Format is a file as gofmt writes it.
func Format(name string, src []byte) ([]byte, error) {
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}

	return f.finish(f.src)
}

// unchanged is the file as it was given.
func (f *file) unchanged() []byte {
	if f.crlf {
		return bytes.ReplaceAll(f.src, []byte("\n"), []byte("\r\n"))
	}

	return f.src
}

// lineStart is the offset at which pos's line begins, if only space is before
// pos on it.
func (f *file) lineStart(pos token.Pos) (int, bool) {
	at := f.offset(pos)
	start := bytes.LastIndexByte(f.src[:at], '\n') + 1

	return start, len(bytes.TrimSpace(f.src[start:at])) == 0
}

// before is the splices that add text as the last line inside a bracket.
func (f *file) before(closing token.Pos, text string) splice {
	if start, alone := f.lineStart(closing); alone {
		return splice{start, start, text + "\n"}
	}
	at := f.offset(closing)

	return splice{at, at, "\n" + text + "\n"}
}
