package sheet

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// The most an Excel cell and a sheet's name hold, as UTF-16 code units.
const (
	longestCell  = 32_767
	longestTitle = 31
)

// The styles of stylesPart, by position.
const (
	headingStyle = "1"
	dateStyle    = "2"
	timeStyle    = "3"
	textStyle    = "4"
)

const (
	xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	mainSpace = `http://schemas.openxmlformats.org/spreadsheetml/2006/main`

	typesPart = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`
	rootRelsPart = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	bookRelsPart = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`
	stylesPart = `<styleSheet xmlns="` + mainSpace + `">` +
		`<numFmts count="2"><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd"/><numFmt numFmtId="165" formatCode="yyyy\-mm\-dd\ hh:mm:ss"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs>` +
		`<cellXfs count="5"><xf xfId="0"/><xf fontId="1" applyFont="1" xfId="0"/><xf numFmtId="164" applyNumberFormat="1" xfId="0"/>` +
		`<xf numFmtId="165" applyNumberFormat="1" xfId="0"/><xf numFmtId="49" quotePrefix="1" applyNumberFormat="1" xfId="0"/></cellXfs></styleSheet>`
)

var (
	number = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	// Day 0 of Excel, which counts a 29 February 1900 that never was: only
	// days after it are right.
	epoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	first = time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC)
)

type excel struct {
	zip   *zip.Writer
	sheet io.Writer
	row   bytes.Buffer
	rows  int
}

func newExcel(w io.Writer, title string, headings []string) (Writer, error) {
	x := &excel{zip: zip.NewWriter(w)}

	var name bytes.Buffer
	if err := xml.EscapeText(&name, []byte(sheetTitle(title))); err != nil {
		return nil, fmt.Errorf("writing Excel: %w", err)
	}
	book := `<workbook xmlns="` + mainSpace + `" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="` + name.String() + `" sheetId="1" r:id="rId1"/></sheets></workbook>`
	for _, part := range [][2]string{
		{"[Content_Types].xml", typesPart},
		{"_rels/.rels", rootRelsPart},
		{"xl/workbook.xml", book},
		{"xl/_rels/workbook.xml.rels", bookRelsPart},
		{"xl/styles.xml", stylesPart},
	} {
		if _, err := x.part(part[0], part[1]); err != nil {
			return nil, err
		}
	}

	// Wide enough for a date and time, which a narrow column shows as ####.
	columns := ""
	if len(headings) > 0 {
		columns = `<cols><col min="1" max="` + strconv.Itoa(len(headings)) + `" width="20" customWidth="1"/></cols>`
	}
	sheet, err := x.part("xl/worksheets/sheet1.xml", `<worksheet xmlns="`+mainSpace+`"><sheetViews><sheetView workbookViewId="0">`+
		`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`+columns+`<sheetData>`)
	if err != nil {
		return nil, err
	}
	x.sheet = sheet

	x.row.WriteString("<row>")
	for _, heading := range headings {
		if err := x.text(headingStyle, heading); err != nil {
			return nil, err
		}
	}

	return x, x.end()
}

// part starts a file of the workbook, which the next one ends.
func (x *excel) part(name, content string) (io.Writer, error) {
	w, err := x.zip.Create(name)
	if err != nil {
		return nil, fmt.Errorf("writing Excel: %w", err)
	}
	if _, err := io.WriteString(w, xmlHeader+content); err != nil {
		return nil, fmt.Errorf("writing Excel: %w", err)
	}

	return w, nil
}

func (x *excel) Row(values []Value) error {
	if x.rows++; x.rows > MostRows {
		return errFull
	}
	x.row.WriteString("<row>")
	for _, v := range values {
		if err := x.cell(v); err != nil {
			return err
		}
	}

	return x.end()
}

func (x *excel) end() error {
	x.row.WriteString("</row>")
	_, err := x.sheet.Write(x.row.Bytes())
	x.row.Reset()
	if err != nil {
		return fmt.Errorf("writing Excel: %w", err)
	}

	return nil
}

// cell writes a value as its kind, or as text where Excel would change it.
func (x *excel) cell(v Value) error {
	switch {
	case v.Empty:
		x.row.WriteString("<c/>")

		return nil
	case v.Kind == Number && exact(v.Text):
		x.value("", "", v.Text)

		return nil
	case v.Kind == Float:
		if f, ok := finite(v.Text); ok {
			x.value("", "", strconv.FormatFloat(f, 'g', 15, 64))

			return nil
		}
	case v.Kind == Bool:
		if b, err := strconv.ParseBool(v.Text); err == nil {
			truth := "0"
			if b {
				truth = "1"
			}
			x.value(` t="b"`, "", truth)

			return nil
		}
	case v.Kind == Date:
		if day, ok := serial(time.DateOnly, v.Text); ok {
			x.value("", dateStyle, day)

			return nil
		}
	case v.Kind == DateTime:
		if day, ok := serial(time.RFC3339, v.Text); ok {
			x.value("", timeStyle, day)

			return nil
		}
	}

	return x.text(textStyle, v.Text)
}

// value writes what is safe as it is: nothing a person typed.
func (x *excel) value(kind, style, v string) {
	x.row.WriteString("<c" + kind)
	if style != "" {
		x.row.WriteString(` s="` + style + `"`)
	}
	x.row.WriteString("><v>" + v + "</v></c>")
}

func (x *excel) text(style, s string) error {
	x.row.WriteString(`<c t="inlineStr" s="` + style + `"><is><t xml:space="preserve">`)
	if err := xml.EscapeText(&x.row, []byte(literal(fitted(clean(s))))); err != nil {
		return fmt.Errorf("writing Excel: %w", err)
	}
	x.row.WriteString("</t></is></c>")

	return nil
}

func (x *excel) Close() error {
	if _, err := io.WriteString(x.sheet, "</sheetData></worksheet>"); err != nil {
		return fmt.Errorf("writing Excel: %w", err)
	}
	if err := x.zip.Close(); err != nil {
		return fmt.Errorf("writing Excel: %w", err)
	}

	return nil
}

// exact says whether Excel keeps every digit of a number.
func exact(s string) bool {
	if !number.MatchString(s) {
		return false
	}
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")

	return len(strings.TrimLeft(whole+strings.TrimRight(fraction, "0"), "0")) <= 15
}

// finite reads a number that a cell can hold.
func finite(s string) (float64, bool) {
	f, err := strconv.ParseFloat(s, 64)

	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// serial is a time as Excel counts it, in days.
func serial(layout, s string) (string, bool) {
	at, err := time.Parse(layout, s)
	if err != nil || at.Before(first) || at.UTC().Year() > 9999 {
		return "", false
	}

	// Seconds, because a Duration ends after 292 years.
	return strconv.FormatFloat(float64(at.Unix()-epoch.Unix())/86_400, 'f', -1, 64), true
}

// fitted cuts a text to what a cell holds.
func fitted(s string) string {
	units, cut := 0, 0
	for i, r := range s {
		n := utf16.RuneLen(r)
		if units+n < longestCell {
			cut = i + utf8.RuneLen(r)
		}
		if units += n; units > longestCell {
			return s[:cut] + "…"
		}
	}

	return s
}

// literal keeps Excel from reading "_x000D_" as the character it names.
func literal(s string) string {
	if !strings.Contains(s, "_x") {
		return s
	}
	var out strings.Builder
	for i := range len(s) {
		if s[i] == '_' && named(s[i:]) {
			out.WriteString("_x005F")
		}
		out.WriteByte(s[i])
	}

	return out.String()
}

func named(s string) bool {
	if len(s) < 7 || s[1] != 'x' || s[6] != '_' {
		return false
	}
	_, err := strconv.ParseUint(s[2:6], 16, 16)

	return err == nil
}

// sheetTitle is a title a sheet can have.
func sheetTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]:*?/\\\t\r\n", r) {
			return ' '
		}

		return r
	}, clean(s))
	units := 0
	for i, r := range s {
		if units += utf16.RuneLen(r); units > longestTitle {
			s = s[:i]

			break
		}
	}
	// Excel keeps "History" for itself.
	if s = strings.Trim(s, " '"); s == "" || strings.EqualFold(s, "history") {
		return "Export"
	}

	return s
}
