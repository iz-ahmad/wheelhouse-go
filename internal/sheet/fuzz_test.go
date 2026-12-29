package sheet_test

import (
	"bytes"
	"encoding/csv"
	"regexp"
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
)

var plain = regexp.MustCompile(`^[+-]?\d+(\.\d+)?$`)

// Whatever the text, both files can be read again, and no cell of the CSV file
// starts a formula.
func FuzzSheet(f *testing.F) {
	for _, seed := range []string{"", "=1+1", "a,b\"c\r\nd", "x;=1", "+0\n0", "x\n\"-a", "\x00\x1b\xff\uffff", "_x000D_", "]]>", "-5", "\t", "'"} {
		f.Add(seed, seed)
	}
	f.Fuzz(func(t *testing.T, heading, value string) {
		row := []sheet.Value{text(value), {Kind: sheet.Number, Text: value}, {Kind: sheet.Date, Text: value}, {Kind: sheet.DateTime, Text: value}, {Kind: sheet.Bool, Text: value}}

		parts(t, written(t, sheet.Excel, []string{heading, "B", "C", "D", "E"}, row))

		read := csv.NewReader(bytes.NewReader(written(t, sheet.CSV, []string{heading, "B", "C", "D", "E"}, row)))
		rows, err := read.ReadAll()
		if err != nil || len(rows) != 2 {
			t.Fatalf("got %q, %v", rows, err)
		}
		for _, record := range rows {
			for _, cell := range record {
				if cell != "" && strings.ContainsRune("=+-@\t\r\n", rune(cell[0])) && !plain.MatchString(cell) {
					t.Errorf("a cell starts a formula: %q", cell)
				}
				for i := range len(cell) {
					if !strings.ContainsRune(";\t\n", rune(cell[i])) {
						continue
					}
					part := strings.TrimLeft(cell[i+1:], `"`)
					if end := strings.IndexAny(part, ";\t\n"); end >= 0 {
						part = part[:end]
					}
					if part != "" && strings.ContainsRune("=+-@", rune(part[0])) && !plain.MatchString(part) {
						t.Errorf("a part of a cell starts a formula: %q", cell)
					}
				}
			}
		}
	})
}
