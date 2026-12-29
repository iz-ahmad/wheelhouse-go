package sheet_test

import (
	"bytes"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
)

func text(s string) sheet.Value { return sheet.Value{Text: s} }

func written(t *testing.T, f sheet.Format, headings []string, rows ...[]sheet.Value) []byte {
	t.Helper()

	var out bytes.Buffer
	w, err := sheet.New(&out, f, "Products", headings)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if err := w.Row(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

func TestCSV(t *testing.T) {
	t.Parallel()

	got := string(written(t, sheet.CSV, []string{"Name", "Note"}, []sheet.Value{text("Chair, red"), text(`say "hi"`)}, []sheet.Value{{Empty: true}, text("a\nb")}))

	want := "Name,Note\r\n\"Chair, red\",\"say \"\"hi\"\"\"\r\n,\"a\r\nb\"\r\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A blank line is skipped by readers, so one empty value is written as quotes.
func TestCSVKeepsAnEmptyRow(t *testing.T) {
	t.Parallel()

	got := string(written(t, sheet.CSV, []string{"A"}, []sheet.Value{{Empty: true}}, []sheet.Value{text("x")}))
	if got != "A\r\n\"\"\r\nx\r\n" {
		t.Errorf("got %q", got)
	}
}

func TestCSVTextIsNeverAFormula(t *testing.T) {
	t.Parallel()

	for given, want := range map[string]string{
		"=1+1":    "'=1+1",
		"@x":      "'@x",
		"\tx":     "'\tx",
		"\rx":     "\"'\r\nx\"",
		"\nx":     "\"'\r\nx\"",
		"+880 17": "'+880 17",
		"-x":      "'-x",
		"\x00=1":  "'=1",
		"-5":      "-5",
		"+88017":  "+88017",
		"-1.50":   "-1.50",
		"a=b":     "a=b",
	} {
		got := string(written(t, sheet.CSV, []string{"A"}, []sheet.Value{text(given)}))
		if got != "A\r\n"+want+"\r\n" {
			t.Errorf("%q: got %q, want the cell %q", given, got, want)
		}
	}

	got := string(written(t, sheet.CSV, []string{"=A"}, []sheet.Value{{Kind: sheet.Number, Text: "-5"}}, []sheet.Value{{Kind: sheet.Number, Text: "-Inf"}}))
	if got != "'=A\r\n-5\r\n'-Inf\r\n" {
		t.Errorf("headings and numbers: got %q", got)
	}
}

// Where the list separator is a semicolon, as in much of Europe, a spreadsheet
// starts a new cell at each one, inside a text too.
func TestCSVTextIsNeverAFormulaAfterAnotherSeparator(t *testing.T) {
	t.Parallel()

	for given, want := range map[string]string{
		"x;=1+1;":    "x;'=1+1;",
		"+1;x":       "'+1;x",
		"+1\n2":      "\"'+1\r\n2\"",
		"x;@a":       "x;'@a",
		"x\t+a":      "x\t'+a",
		"x\n=1+1":    "\"x\r\n'=1+1\"",
		"x\r=1+1":    "\"x\r\n'=1+1\"",
		"x;\"=1+1":   "\"x;'\"\"=1+1\"",
		"x;;-a":      "x;;'-a",
		"=a;=b":      "'=a;'=b",
		"a;-5;+1.5":  "a;-5;+1.5",
		"a; b;c=d":   "a; b;c=d",
		"one\n\ntwo": "\"one\r\n\r\ntwo\"",
	} {
		got := string(written(t, sheet.CSV, []string{"A"}, []sheet.Value{text(given)}))
		if got != "A\r\n"+want+"\r\n" {
			t.Errorf("%q: got %q, want the cell %q", given, got, want)
		}
	}
}
