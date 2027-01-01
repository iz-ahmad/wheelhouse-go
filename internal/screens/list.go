package screens

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/auth"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// How much of a search is used.
const longestSearch = 200

// Request is what a list was asked for. Nothing in it is trusted.
type Request struct {
	Search string
	// Sort is a column's name, with "-" in front for descending.
	Sort string
	Page pagination.Page
	// Cursor is where a list paged by cursor starts, instead of Page's number.
	Cursor string
	// Tab is a tab's name, and Filters are each "name:value".
	Tab     string
	Filters []string
	// Where is the advanced filter, as JSON.
	Where string
	// Via keeps what a parent's relationship reaches: the parent resource's
	// slug, the relationship and the parent's key, with a slash between.
	Via string
}

// List is one page of a resource's records.
type List struct {
	Rows []Row
	// Total is nil for a resource with NoTotal.
	Total *records.Counted
	More  bool
	// Previous and Next are cursors, for a resource with CursorPaging.
	Previous, Next string
	// Sort is the order used, Tab the tab, and Filters what narrowed it.
	Sort    string
	Tab     string
	Filters []Applied
	// Where names the records the advanced filter's pickers matched.
	Where []AppliedWhere
	// Fallback says the search engine didn't answer.
	Fallback bool
}

// Row is one record.
type Row struct {
	Key   string
	Cells map[string]Cell
}

// Cell is one value, ready to show.
type Cell struct {
	// Value is nil when there is none, or when the user may not see it.
	Value                 *string
	Label, Tone, Currency string
	// Decimals is set for an amount that isn't in ISO 4217 minor units.
	Decimals *int
	// Translate says the label is the panel's text and not the record's.
	Translate bool
}

// CleanSearch drops what no database can search for, reads tabs and line
// breaks as spaces, and keeps the start of a very long text.
func CleanSearch(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case !unicode.IsControl(r):
			return r
		case unicode.IsSpace(r):
			return ' '
		default:
			return -1
		}
	}, strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\r\n", "\n"))
	runes := []rune(strings.TrimSpace(text))

	return strings.TrimSpace(string(runes[:min(len(runes), longestSearch)]))
}

// List reads a page of the records the user in ctx may see. The caller says
// whether they may open the list at all.
func (s *Screen) List(ctx context.Context, req Request) (List, error) {
	sort, column, desc := s.order(req.Sort)

	query, shown, applied, named, err := s.matches(ctx, req)
	if err != nil {
		return List{}, err
	}
	query.Sort, query.Desc, query.ByRank = column, desc, req.Sort == ""
	query.Page, query.Total = req.Page, s.counting()
	query.Cursors, query.Cursor = s.Paging == resource.CursorPaging, req.Cursor
	for _, c := range s.Columns {
		switch {
		case c.Relation != nil:
			query.Columns = append(query.Columns, c.Relation.ForeignKey)
		default:
			query.Columns = append(query.Columns, c.Field.Name)
			if c.Currency != nil {
				query.Columns = append(query.Columns, c.Currency.Name)
			}
		}
	}

	page, err := s.from(req.Tab).List(ctx, query)
	if err != nil {
		return List{}, err
	}
	related, err := s.related(ctx, s.Columns, page.Records)
	if err != nil {
		return List{}, err
	}

	list := List{
		Rows: make([]Row, len(page.Records)), Total: page.Total, More: page.More, Previous: page.Previous, Next: page.Next,
		Sort: sort, Filters: applied, Where: named, Fallback: page.Fallback,
	}
	if page.Ranked {
		list.Sort = ""
	}
	if query.Narrow != nil || req.Via == "" {
		list.Tab = shown.Name()
	}
	if s.inTrash(req.Tab) {
		list.Tab = TrashTab
	}
	for i, record := range page.Records {
		value := reflect.ValueOf(record).Elem()
		list.Rows[i] = Row{Key: keyOf(value, s.Model.Key), Cells: s.cells(ctx, s.Columns, value, related, longestText)}
	}
	if query.Via != nil {
		if err := s.joinCells(ctx, req.Via, *query.Via, page.Records, list.Rows); err != nil {
			return List{}, err
		}
	}

	return list, nil
}

// matches is which records a request asks for: the user's scope, the tab, the
// filters, the advanced filter and the search. A list and a run over all that
// match share it.
func (s *Screen) matches(ctx context.Context, req Request) (records.Query, tab.Tab, []Applied, []AppliedWhere, error) {
	query := records.Query{
		Scope:    s.Visible(ctx),
		Search:   CleanSearch(req.Search),
		SearchIn: s.SearchIn(),
		Key:      s.Model.Key.Name,
		Engine:   s.Engine,
	}
	shown, tabbed := s.tab(req.Tab)
	// A table shows all of a parent's records unless a tab is asked for.
	if tabbed && !s.inTrash(req.Tab) && (req.Via == "" || req.Tab != "") {
		query.Narrow = shown.Narrow(ctx)
	}
	if req.Via != "" {
		via, _, err := s.Via(ctx, req.Via)
		if err != nil {
			return records.Query{}, shown, nil, nil, err
		}
		query.Via = &via
	}
	matches, applied, err := s.narrow(ctx, req.Filters)
	if err != nil {
		return records.Query{}, shown, nil, nil, err
	}
	where, named, err := s.where(ctx, req.Where)
	query.Matches, query.Where = matches, where

	return query, shown, applied, named, err
}

// counting is the resource's Total, whose values are in the same order.
func (s *Screen) counting() records.Counting {
	return records.Counting(s.Total)
}

// Matching counts what a run over all that match would act on, up to the most
// it may. The caller says whether the user may open the list at all.
func (s *Screen) Matching(ctx context.Context, req Request, most int) (records.Counted, error) {
	query, _, _, _, err := s.matches(ctx, req)
	if err != nil {
		return records.Counted{}, err
	}
	query.Most = most
	counted, err := s.from(req.Tab).Matching(ctx, query)

	return counted, searchDown(ctx, err)
}

// SearchIn are the columns of the model that a search looks in.
func (s *Screen) SearchIn() []string {
	var out []string
	for _, c := range s.Columns {
		if c.Searchable && c.Relation == nil {
			out = append(out, c.Field.Name)
		}
	}

	return out
}

// order takes the requested sort only if the list offers it.
func (s *Screen) order(requested string) (sort, column string, desc bool) {
	name, desc := strings.CutPrefix(requested, "-")
	if at := slices.IndexFunc(s.Columns, func(c Column) bool { return c.Name == name && c.Sortable && c.Relation == nil }); at >= 0 {
		return requested, s.Columns[at].Field.Name, desc
	}

	name, desc = strings.CutPrefix(s.Sort, "-")
	if amount, _, money := s.Model.Money(name); money {
		name = amount.Name
	}

	return s.Sort, name, desc
}

// cells are what the columns show of a record, with the related records read
// for it.
func (s *Screen) cells(ctx context.Context, columns []Column, record reflect.Value, related map[string]map[string]reflect.Value, longest int) map[string]Cell {
	out := map[string]Cell{}
	for _, c := range columns {
		from := record
		if c.Relation != nil {
			from = related[c.Relation.Name][foreignKey(s.Model, record, c.Relation)]
		}
		out[c.Name] = cell(ctx, c, from, longest)
	}

	return out
}

// related reads each relationship's records for a page in one query, keyed by
// the column the foreign keys point at.
func (s *Screen) related(ctx context.Context, shown []Column, page []any) (map[string]map[string]reflect.Value, error) {
	found := map[string]map[string]reflect.Value{}
	for _, c := range shown {
		if c.Relation == nil || found[c.Relation.Name] != nil {
			continue
		}
		found[c.Relation.Name] = map[string]reflect.Value{}

		var keys []any
		seen := map[string]bool{}
		for _, record := range page {
			value := reflect.ValueOf(record).Elem()
			key := foreignKey(s.Model, value, c.Relation)
			if key != "" && !seen[key] {
				seen[key] = true
				field, _ := s.Model.Column(c.Relation.ForeignKey)
				v, _ := plain(fieldOf(value, field.Index))
				keys = append(keys, v.Interface())
			}
		}
		if len(keys) == 0 {
			continue
		}

		model, err := meta.Of(c.Relation.Related)
		if err != nil {
			return nil, err
		}
		var columns []string
		for _, other := range shown {
			if other.Relation != nil && other.Relation.Name == c.Relation.Name {
				columns = append(columns, other.Field.Name)
				if other.Currency != nil {
					columns = append(columns, other.Currency.Name)
				}
			}
		}

		related, err := relatedRecords(ctx, c, columns, keys)
		if err != nil {
			return nil, err
		}
		owner, ok := model.Column(c.Relation.OwnerKey)
		if !ok {
			continue
		}
		for _, record := range related {
			value := reflect.ValueOf(record).Elem()
			found[c.Relation.Name][keyOf(value, owner)] = value
		}
	}

	return found, nil
}

// A model with a resource is shown by that resource's rules.
func relatedRecords(ctx context.Context, c Column, columns []string, keys []any) ([]any, error) {
	if c.Related == nil {
		return records.RelatedByKeys(ctx, c.Relation.Related, c.Relation.OwnerKey, columns, keys)
	}

	err := c.Related.MayViewAny(ctx)
	var denial *auth.Denial
	switch {
	case errors.As(err, &denial):
		return nil, nil
	case err != nil:
		return nil, err
	}

	// A label that went blank would look like lost data, so one in the trash
	// is still named.
	return c.Related.Source.WithTrash().ByKeys(ctx, c.Related.Visible(ctx), c.Relation.OwnerKey, columns, keys)
}

// foreignKey is empty when the record points at nothing.
func foreignKey(model *meta.Model, record reflect.Value, relation *meta.Relation) string {
	field, ok := model.Column(relation.ForeignKey)
	if !ok {
		return ""
	}

	return keyOf(record, field)
}

func keyOf(record reflect.Value, field meta.Column) string {
	v, ok := plain(fieldOf(record, field.Index))
	if !ok {
		return ""
	}

	return format("", v)
}
