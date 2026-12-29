package sheet

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var plainNumber = regexp.MustCompile(`^[+-]?\d+(\.\d+)?$`)

// Text starting like this is a formula to a spreadsheet, unless it is a number.
const formulaStarts = "=+-@\t\n"

var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

type csvFile struct {
	out    *csv.Writer
	under  io.Writer
	record []string
	rows   int
}

func newCSV(w io.Writer, headings []string) (Writer, error) {
	f := &csvFile{out: csv.NewWriter(w), under: w}
	f.out.UseCRLF = true
	for _, heading := range headings {
		f.record = append(f.record, inert(heading))
	}

	return f, f.write()
}

// Where a spreadsheet that doesn't split at commas can start another cell: at
// the list separator of much of Europe, at a tab and at a line break.
const cellBreaks = ";\t\n"

// inert is text that no spreadsheet runs. A lone carriage return would be lost,
// so every line break is written as one.
func inert(s string) string {
	s = lineBreaks.Replace(clean(s))

	var out strings.Builder
	if runs(s, formulaStarts) {
		out.WriteByte('\'')
	}
	for {
		i := strings.IndexAny(s, cellBreaks)
		if i < 0 {
			out.WriteString(s)

			return out.String()
		}
		out.WriteString(s[:i+1])
		s = s[i+1:]
		// A quote at the start of a cell is taken away before the rest is read.
		cell := strings.TrimLeft(s, `"`)
		if end := strings.IndexAny(cell, cellBreaks); end >= 0 {
			cell = cell[:end]
		}
		if runs(cell, "=+-@") {
			out.WriteByte('\'')
		}
	}
}

// runs says a spreadsheet would take a cell of s for a formula.
func runs(s, starts string) bool {
	return s != "" && strings.IndexByte(starts, s[0]) >= 0 && !plainNumber.MatchString(s)
}

func (f *csvFile) Row(values []Value) error {
	if f.rows++; f.rows > MostRows {
		return errFull
	}
	f.record = f.record[:0]
	for _, v := range values {
		if v.Empty {
			v.Text = ""
		}
		f.record = append(f.record, inert(v.Text))
	}

	return f.write()
}

func (f *csvFile) write() error {
	// One empty value would be a blank line, which readers skip.
	if len(f.record) == 1 && f.record[0] == "" {
		f.out.Flush()
		if err := f.out.Error(); err != nil {
			return fmt.Errorf("writing CSV: %w", err)
		}
		if _, err := io.WriteString(f.under, "\"\"\r\n"); err != nil {
			return fmt.Errorf("writing CSV: %w", err)
		}

		return nil
	}
	if err := f.out.Write(f.record); err != nil {
		return fmt.Errorf("writing CSV: %w", err)
	}

	return nil
}

func (f *csvFile) Close() error {
	f.out.Flush()
	if err := f.out.Error(); err != nil {
		return fmt.Errorf("writing CSV: %w", err)
	}

	return nil
}
