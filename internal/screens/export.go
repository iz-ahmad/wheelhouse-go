package screens

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// How many records are read at a time, so that a file of any size needs the
// memory of one part.
const exportBatch = 500

// Export is what a list was asked to write to a file. Nothing in it is trusted.
type Export struct {
	// Request is the tab, search, filters and sort. Its page is ignored.
	Request Request
	// Columns are names. None means every column the list shows at first.
	Columns []string
	// Keys are a selection, and then only Request's Tab and Sort count.
	Keys   []string
	Format sheet.Format
}

// MayExport returns nil, a *auth.Denial, or why it couldn't be decided.
func (s *Screen) MayExport(ctx context.Context) error {
	if err := s.MayViewAny(ctx); err != nil {
		return err
	}
	if s.Policy != nil {
		return s.Policy.MayExport(ctx)
	}

	return s.open()
}

// ExportName is what an export's file is called, such as
// products-2026-12-29.xlsx.
func (s *Screen) ExportName(ctx context.Context, f sheet.Format) string {
	return s.Slug + "-" + date.Now(ctx).Format(time.DateOnly) + "." + string(f)
}

// Exported is the keys of the records to write, in order and at most most of
// them. more says there are others. The caller says whether the user may
// export at all.
func (s *Screen) Exported(ctx context.Context, e Export, most int) (keys []any, more bool, err error) {
	if _, err := s.exportColumns(ctx, e.Columns); err != nil {
		return nil, false, err
	}

	query := records.Query{Scope: s.Visible(ctx), Key: s.Model.Key.Name}
	if len(e.Keys) > 0 {
		chosen, err := s.chosenKeys(ctx, e.Keys)
		// A match with no values would keep every record.
		if err != nil || len(chosen) == 0 {
			return nil, false, err
		}
		query.Matches = []records.Match{{Column: s.Model.Key.Name, In: chosen}}
	} else {
		if query, _, _, _, err = s.matches(ctx, e.Request); err != nil {
			return nil, false, err
		}
	}
	_, query.Sort, query.Desc = s.order(e.Request.Sort)

	keys, err = s.from(e.Request.Tab).Ordered(ctx, query, most+1)
	switch {
	case errors.Is(err, records.ErrSearchDown):
		return nil, false, web.Errorf(http.StatusServiceUnavailable, "%s",
			lang.Get(ctx, "The search service isn't answering, so the list can't be exported. Try again."))
	case err != nil:
		return nil, false, err
	}

	return keys[:min(len(keys), most)], len(keys) > most, nil
}

// Narrowing is what narrows the list for the user in ctx: the tab shown, each
// filter value that applies and the advanced filter, in a fixed order.
func (s *Screen) Narrowing(ctx context.Context, req Request) ([]string, error) {
	_, shown, applied, named, err := s.matches(ctx, req)
	if err != nil {
		return nil, err
	}

	return s.narrowing(req, shown, applied, named), nil
}

func (s *Screen) narrowing(req Request, shown tab.Tab, applied []Applied, named []AppliedWhere) []string {
	var out []string
	for _, f := range applied {
		for _, c := range f.Choices {
			out = append(out, f.Name+":"+c.Value)
		}
	}
	// The records a picker matched can differ for the same text.
	if req.Where != "" {
		out = append(out, "where:"+req.Where)
		for _, w := range named {
			for _, c := range w.Choices {
				out = append(out, "where:"+w.Field+":"+c.Value)
			}
		}
	}
	slices.Sort(out)
	if s.inTrash(req.Tab) {
		return append(out, "trash")
	}

	return append(out, "tab:"+shown.Name())
}

// Shape is a digest of what the policy's Scope and the tab make of the query
// for the user in ctx. Where a job's differs, it would read other records.
func (s *Screen) Shape(ctx context.Context, req Request) (string, error) {
	query, _, _, _, err := s.matches(ctx, req)
	if err != nil {
		return "", err
	}

	return s.shape(ctx, req.Tab, query)
}

func (s *Screen) shape(ctx context.Context, name string, query records.Query) (string, error) {
	statement, bound, err := s.from(name).Shape(ctx, query)
	if err != nil {
		return "", err
	}
	text := []byte(statement)
	for _, value := range bound {
		if value, lasts := lasting(value); lasts {
			text = fmt.Appendf(text, "\x00%T:%v", value, value)
		}
	}
	digest := sha256.Sum256(text)

	return hex.EncodeToString(digest[:]), nil
}

// lasting is a bound value as it compares later, and false for a time, which
// comes from the clock.
func lasting(value any) (any, bool) {
	if v := reflect.ValueOf(value); v.Kind() == reflect.Pointer && v.IsNil() {
		return nil, true
	}
	if valuer, ok := value.(driver.Valuer); ok {
		// One that fails here fails the query itself.
		if kept, err := valuer.Value(); err == nil {
			value = kept
		}
	}
	if v := reflect.ValueOf(value); v.Kind() == reflect.Pointer && !v.IsNil() {
		value = v.Elem().Interface()
	}
	_, clock := value.(time.Time)

	return value, !clock
}

// chosenKeys are a selection's keys that could be keys at all.
func (s *Screen) chosenKeys(ctx context.Context, sent []string) ([]any, error) {
	if len(sent) > MostSelected {
		return nil, &Refused{Message: lang.Get(ctx, "Select at most 100 records at a time.")}
	}

	var keys []any
	for _, text := range sent {
		if key, ok := parseKey(s.Model, s.Model.Key, text); ok {
			keys = append(keys, widened(reflect.ValueOf(key)))
		}
	}

	return keys, nil
}

// exportColumns are the named columns in the list's order. A name the list
// doesn't have is left out.
func (s *Screen) exportColumns(ctx context.Context, names []string) ([]Column, error) {
	var out []Column
	for _, c := range s.Columns {
		if len(names) == 0 && !c.Hidden || slices.Contains(names, c.Name) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, &Refused{Message: lang.Get(ctx, "Show at least one column to export.")}
	}

	return out, nil
}

// WriteExport writes the records with the keys, as [Screen.Exported] gave them.
// A record the user may no longer see is left out. wrote, unless nil, is told
// after each part how many keys are done, and its error ends the export.
func (s *Screen) WriteExport(ctx context.Context, e Export, keys []any, w io.Writer, wrote func(done int) error) error {
	columns, err := s.exportColumns(ctx, e.Columns)
	if err != nil {
		return err
	}

	var headings, selected []string
	for _, c := range columns {
		headings = append(headings, headingsOf(ctx, c)...)
		selected = append(selected, read(c)...)
	}

	file, err := sheet.New(w, e.Format, lang.Get(ctx, s.Label), headings)
	if err != nil {
		return err
	}
	done := 0
	for part := range slices.Chunk(keys, exportBatch) {
		if err := s.writePart(ctx, file, e.Request.Tab, columns, selected, part); err != nil {
			return err
		}
		done += len(part)
		if wrote != nil {
			if err := wrote(done); err != nil {
				return err
			}
		}
	}

	return file.Close()
}

func (s *Screen) writePart(ctx context.Context, file sheet.Writer, tab string, columns []Column, selected []string, keys []any) error {
	found, err := s.from(tab).ByKeys(ctx, s.Visible(ctx), s.Model.Key.Name, selected, keys)
	if err != nil {
		return err
	}
	related, err := s.related(ctx, columns, found)
	if err != nil {
		return err
	}
	byKey := make(map[string]reflect.Value, len(found))
	for _, record := range found {
		value := reflect.ValueOf(record).Elem()
		byKey[keyOf(value, s.Model.Key)] = value
	}

	var row []sheet.Value
	// The database answers in its own order.
	for _, key := range keys {
		value, ok := plain(reflect.ValueOf(key))
		if !ok {
			continue
		}
		record, ok := byKey[format("", value)]
		if !ok {
			continue
		}
		row = row[:0]
		for _, c := range columns {
			row = s.appendColumn(ctx, row, c, record, related)
		}
		if err := file.Row(row); err != nil {
			return err
		}
	}

	return nil
}

// ownCurrency says each record names the currency of the column's amount.
func ownCurrency(c Column) bool {
	return c.Display == nil && c.Currency != nil && (c.Kind == spec.Money || c.Kind == spec.Decimal)
}

func headingsOf(ctx context.Context, c Column) []string {
	label := lang.Get(ctx, c.Label)
	switch {
	case c.Display != nil:
	case ownCurrency(c):
		return []string{label, lang.Get(ctx, ":name currency", "name", label)}
	case c.Column.Currency != "" && (c.Kind == spec.Money || c.Kind == spec.Decimal):
		return []string{label + " (" + c.Column.Currency + ")"}
	case c.Kind == spec.DateTime:
		return []string{label + " (UTC)"}
	}

	return []string{label}
}

// appendColumn adds what a column writes of a listed record, from the record or
// from those it is related to.
func (s *Screen) appendColumn(ctx context.Context, row []sheet.Value, c Column, record reflect.Value, found related) []sheet.Value {
	switch {
	case c.TypeColumn != nil:
		written := s.cellOf(ctx, c, record, found, 0).Value
		if written == nil {
			return append(row, sheet.Value{Empty: true})
		}

		return append(row, sheet.Value{Text: *written})
	case c.Reach != nil:
		group := found.reached[c.Relation.Name][keyOf(record, s.Model.Key)]
		if many(c.Reach) {
			written := several(ctx, c, group, 0).Value
			if written == nil {
				return append(row, sheet.Value{Empty: true})
			}

			return append(row, sheet.Value{Text: *written})
		}
		record = reflect.Value{}
		if len(group.Records) > 0 {
			record = reflect.ValueOf(group.Records[0]).Elem()
		}
	case c.Relation != nil:
		record = found.pointed[c.Relation.Name][foreignKey(s.Model, record, c.Relation)]
	}

	return appendValues(ctx, row, c, record)
}

// appendValues adds what a column writes of a record: one value, or an amount
// and its currency.
func appendValues(ctx context.Context, row []sheet.Value, c Column, record reflect.Value) []sheet.Value {
	// Nothing is cut: a file has room for the whole of a text.
	shown := cell(ctx, c, record, 0)
	value := sheet.Value{Empty: shown.Value == nil}
	if !value.Empty {
		value.Text = *shown.Value
	}
	switch {
	case c.Display != nil:
	case c.Kind == spec.Badge:
		value.Text = shown.Label
		if shown.Translate {
			value.Text = lang.Get(ctx, shown.Label)
		}
	case c.Kind == spec.Money:
		value.Kind = sheet.Number
		if integer.MatchString(value.Text) {
			value.Text = shifted(value.Text, currency.Decimals(shown.Currency, c.Cents))
		}
	case c.Kind == spec.Boolean || c.Field.Family == meta.Boolean:
		value.Kind = sheet.Bool
	case c.Kind == spec.Date || c.Field.Family == meta.Date:
		value.Kind = sheet.Date
	case c.Kind == spec.DateTime || c.Field.Family == meta.DateTime:
		value.Kind = sheet.DateTime
	case c.Kind == spec.Decimal || c.Field.Family == meta.Number || c.Field.Family == meta.Decimal:
		value.Kind = sheet.Number
		if isFloat(c.Field.Type) {
			value.Kind = sheet.Float
		}
	}
	row = append(row, value)
	if ownCurrency(c) {
		row = append(row, sheet.Value{Text: shown.Currency, Empty: shown.Currency == ""})
	}

	return row
}

var integer = regexp.MustCompile(`^-?[0-9]+$`)

// shifted is an amount in minor units with the point put in.
func shifted(minor string, decimals int) string {
	if decimals == 0 {
		return minor
	}
	digits, negative := strings.CutPrefix(minor, "-")
	digits = strings.Repeat("0", max(0, decimals+1-len(digits))) + digits
	out := digits[:len(digits)-decimals] + "." + digits[len(digits)-decimals:]
	if negative {
		return "-" + out
	}

	return out
}
