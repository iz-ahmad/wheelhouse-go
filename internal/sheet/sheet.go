// Package sheet writes a table as a CSV or an Excel file, a row at a time,
// keeping none of them.
package sheet

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// Format is a kind of file.
type Format string

// The formats.
const (
	CSV   Format = "csv"
	Excel Format = "xlsx"
)

// ContentType is what a file of the format is served as.
func (f Format) ContentType() string {
	if f == Excel {
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}

	return "text/csv; charset=utf-8"
}

// Kind is what a value is.
type Kind int

// The kinds.
const (
	Text Kind = iota
	Number
	Bool
	Date
	DateTime
	// Float is a number held in binary, to about 15 digits.
	Float
)

// Value is one cell, written as the panel formats it: 19.90, true, 2026-12-29
// or 2026-12-29T12:00:00Z.
type Value struct {
	Kind Kind
	Text string
	// Empty is a cell with nothing in it.
	Empty bool
}

// Writer takes the rows below the headings. Close finishes the file, and
// leaves what it was written to open.
type Writer interface {
	Row(values []Value) error
	Close() error
}

// MostRows is how many rows a file holds: Excel ends at 1,048,576.
const MostRows = 1_000_000

var errFull = errors.New("wheelhouse: a file holds at most 1,000,000 rows")

// New starts a file with its headings. The title names an Excel file's sheet.
func New(w io.Writer, f Format, title string, headings []string) (Writer, error) {
	switch f {
	case CSV:
		return newCSV(w, headings)
	case Excel:
		return newExcel(w, title, headings)
	}

	return nil, fmt.Errorf("wheelhouse: %q isn't a format of export: use %q or %q", f, CSV, Excel)
}

// clean makes broken text readable and drops what XML can't hold.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || r >= ' ' && r != 0xFFFE && r != 0xFFFF {
			return r
		}

		return -1
	}, strings.ToValidUTF8(s, "\uFFFD"))
}
