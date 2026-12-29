package sheet_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
)

type cell struct {
	Type  string `xml:"t,attr"`
	Style string `xml:"s,attr"`
	V     string `xml:"v"`
	Text  string `xml:"is>t"`
	F     string `xml:"f"`
}

// parts is every file of a workbook, each of which has to be XML.
func parts(t *testing.T, file []byte) map[string][]byte {
	t.Helper()

	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		d := xml.NewDecoder(bytes.NewReader(content))
		for {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
		out[f.Name] = content
	}

	return out
}

// cells are the rows of the workbook's sheet, the headings first.
func cells(t *testing.T, file []byte) [][]cell {
	t.Helper()

	var read struct {
		Rows []struct {
			Cells []cell `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(parts(t, file)["xl/worksheets/sheet1.xml"], &read); err != nil {
		t.Fatal(err)
	}
	var out [][]cell
	for _, row := range read.Rows {
		out = append(out, row.Cells)
	}

	return out
}

func TestExcelValues(t *testing.T) {
	t.Parallel()

	values := []sheet.Value{
		{Kind: sheet.Number, Text: "19.90"},
		{Kind: sheet.Bool, Text: "true"},
		{Kind: sheet.Bool, Text: "false"},
		{Kind: sheet.Date, Text: "2026-12-29"},
		{Kind: sheet.DateTime, Text: "2026-12-29T12:00:00Z"},
		{Kind: sheet.DateTime, Text: "2026-12-29T18:00:00+06:00"},
		{Kind: sheet.Number, Text: "12345678901234567"},
		{Kind: sheet.Number, Text: "100.0000000000000000"},
		{Kind: sheet.Date, Text: "1900-01-15"},
		{Kind: sheet.Date, Text: "10000-01-01"},
		{Kind: sheet.Number, Text: "NaN"},
		{Empty: true},
	}
	file := written(t, sheet.Excel, []string{"Price"}, values)

	want := []cell{
		{V: "19.90"},
		{Type: "b", V: "1"},
		{Type: "b", V: "0"},
		{Style: "2", V: "46385"},
		{Style: "3", V: "46385.5"},
		{Style: "3", V: "46385.5"},
		{Type: "inlineStr", Style: "4", Text: "12345678901234567"},
		{V: "100.0000000000000000"},
		{Type: "inlineStr", Style: "4", Text: "1900-01-15"},
		{Type: "inlineStr", Style: "4", Text: "10000-01-01"},
		{Type: "inlineStr", Style: "4", Text: "NaN"},
		{},
	}
	rows := cells(t, file)
	if len(rows) != 2 || !slices.Equal(rows[1], want) {
		t.Errorf("got %+v, want %+v", rows, want)
	}
	if !slices.Equal(rows[0], []cell{{Type: "inlineStr", Style: "1", Text: "Price"}}) {
		t.Errorf("headings: got %+v", rows[0])
	}

	found := parts(t, file)
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"} {
		if found[name] == nil {
			t.Errorf("%s is missing", name)
		}
	}
	if !strings.Contains(string(found["xl/worksheets/sheet1.xml"]), `state="frozen"`) {
		t.Error("the headings aren't frozen")
	}
}

// A font without a name is replaced by the reader's own choice, which gave
// headings another typeface than the rows.
func TestHeadingsAreInTheFontOfTheRows(t *testing.T) {
	t.Parallel()

	file := written(t, sheet.Excel, []string{"Name"}, []sheet.Value{text("chair")})

	var styles struct {
		Fonts []struct {
			Name struct {
				Val string `xml:"val,attr"`
			} `xml:"name"`
			Size struct {
				Val string `xml:"val,attr"`
			} `xml:"sz"`
		} `xml:"fonts>font"`
	}
	if err := xml.Unmarshal(parts(t, file)["xl/styles.xml"], &styles); err != nil {
		t.Fatal(err)
	}
	if len(styles.Fonts) != 2 || styles.Fonts[0].Name.Val == "" || styles.Fonts[0].Size.Val == "" || styles.Fonts[1] != styles.Fonts[0] {
		t.Errorf("got %+v", styles.Fonts)
	}
}

func TestExcelTextIsNeverAFormula(t *testing.T) {
	t.Parallel()

	file := written(t, sheet.Excel, []string{"=A"}, []sheet.Value{text("=1+1")}, []sheet.Value{text("+88017")})

	rows := cells(t, file)
	for i, want := range []cell{{Type: "inlineStr", Style: "4", Text: "=1+1"}, {Type: "inlineStr", Style: "4", Text: "+88017"}} {
		if rows[i+1][0] != want {
			t.Errorf("row %d: got %+v, want %+v", i+1, rows[i+1][0], want)
		}
	}
	found := parts(t, file)
	if strings.Contains(string(found["xl/worksheets/sheet1.xml"]), "<f>") {
		t.Error("the sheet has a formula")
	}
	if !strings.Contains(string(found["xl/styles.xml"]), `quotePrefix="1"`) {
		t.Error("no style marks a value as text")
	}
}

func TestAnExcelFileOpensWhateverTheTextHolds(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 40_000)
	emoji := strings.Repeat("😀", 20_000)
	given := []string{"a\x00b\x1bc", "a\xffb", "a\uffffb\ufffe", long, emoji, "a\r\nb", "  spaced  ", "_x000D_ & <b>", ""}
	var row []sheet.Value
	for _, s := range given {
		row = append(row, text(s))
	}

	got := cells(t, written(t, sheet.Excel, []string{"A"}, row))[1]

	want := []string{"abc", "a\ufffdb", "ab", strings.Repeat("a", 32_766) + "…", "", "a\r\nb", "  spaced  ", "_x005F_x000D_ & <b>", ""}
	for i, w := range want {
		if i == 4 {
			// Excel counts a character outside the basic plane as two.
			if n := len(utf16.Encode([]rune(got[i].Text))); n > 32_767 || !strings.HasSuffix(got[i].Text, "…") {
				t.Errorf("emoji: %d units", n)
			}

			continue
		}
		if got[i].Text != w {
			t.Errorf("%.20q: got %.40q, want %.40q", given[i], got[i].Text, w)
		}
	}
}

func TestSheetTitles(t *testing.T) {
	t.Parallel()

	for given, want := range map[string]string{
		"Products":                     "Products",
		"a[b]c:d*e?f/g\\h":             "a b c d e f g h",
		strings.Repeat("x", 40):        strings.Repeat("x", 31),
		strings.Repeat("😀", 20):        strings.Repeat("😀", 15),
		"":                             "Export",
		"///":                          "Export",
		"'quoted'":                     "quoted",
		"History":                      "Export",
		"অর্ডার":                       "অর্ডার",
		"a\x00b":                       "ab",
		strings.Repeat("y", 30) + " z": strings.Repeat("y", 30),
	} {
		var out bytes.Buffer
		w, err := sheet.New(&out, sheet.Excel, given, []string{"A"})
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		var book struct {
			Sheets []struct {
				Name string `xml:"name,attr"`
			} `xml:"sheets>sheet"`
		}
		if err := xml.Unmarshal(parts(t, out.Bytes())["xl/workbook.xml"], &book); err != nil {
			t.Fatal(err)
		}
		if len(book.Sheets) != 1 || book.Sheets[0].Name != want {
			t.Errorf("%q: got %+v, want %q", given, book.Sheets, want)
		}
	}
}

type failing struct{ after int }

func (f *failing) Write(p []byte) (int, error) {
	if f.after -= len(p); f.after < 0 {
		return 0, io.ErrClosedPipe
	}

	return len(p), nil
}

func TestAFileStopsWhenItsReaderDoes(t *testing.T) {
	t.Parallel()

	for _, format := range []sheet.Format{sheet.CSV, sheet.Excel} {
		w, err := sheet.New(&failing{after: 4 << 10}, format, "A", []string{"A"})
		if err != nil {
			t.Fatal(err)
		}
		row := []sheet.Value{text(strings.Repeat("abcdefgh", 100))}
		for i := 0; err == nil && i < 100_000; i++ {
			row[0].Text += "x"
			err = w.Row(row)
			row[0].Text = row[0].Text[:800]
		}
		if err == nil {
			t.Errorf("%s: a reader that went away was never noticed", format)
		}
	}
}

func TestAFileHoldsAMillionRows(t *testing.T) {
	t.Parallel()

	for _, format := range []sheet.Format{sheet.CSV, sheet.Excel} {
		w, err := sheet.New(io.Discard, format, "A", []string{"A"})
		if err != nil {
			t.Fatal(err)
		}
		row := []sheet.Value{{Empty: true}}
		for range sheet.MostRows {
			if err := w.Row(row); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Row(row); err == nil {
			t.Errorf("%s: took more than %d rows", format, sheet.MostRows)
		}
	}
}

// A float carries the noise of binary arithmetic in its last digits, which
// Excel doesn't keep: as text, a sum would skip it without saying so.
func TestAFloatIsANumberInExcel(t *testing.T) {
	t.Parallel()

	values := []sheet.Value{
		{Kind: sheet.Float, Text: "3.3000000000000003"},
		{Kind: sheet.Float, Text: "-0.30000000000000004"},
		{Kind: sheet.Float, Text: "123456789.12345678"},
		{Kind: sheet.Float, Text: "1000000000000000000000"},
		{Kind: sheet.Float, Text: "NaN"},
		{Kind: sheet.Float, Text: "-Inf"},
	}

	want := []cell{
		{V: "3.3"},
		{V: "-0.3"},
		{V: "123456789.123457"},
		{V: "1e+21"},
		{Type: "inlineStr", Style: "4", Text: "NaN"},
		{Type: "inlineStr", Style: "4", Text: "-Inf"},
	}
	if rows := cells(t, written(t, sheet.Excel, []string{"A"}, values)); !slices.Equal(rows[1], want) {
		t.Errorf("got %+v, want %+v", rows[1], want)
	}
	// A CSV file has the number as it is stored.
	if got := string(written(t, sheet.CSV, []string{"A"}, values[:1])); got != "A\r\n3.3000000000000003\r\n" {
		t.Errorf("got %q", got)
	}
}
