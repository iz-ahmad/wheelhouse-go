package screens

import (
	"context"
	"reflect"
	"slices"

	"go.laravel.com/lang"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// The records of one resource that the palette shows.
const mostHits = 5

// Hit is a record the palette found.
type Hit struct{ Key, Title, Detail string }

// Global reports whether the resource takes part: it has a column to search and
// a record page to open.
func (s *Screen) Global() bool {
	return !s.NoGlobalSearch && (s.Policy == nil || s.Policy.Has("view")) &&
		slices.ContainsFunc(s.Columns, func(c Column) bool { return c.Searchable && c.Relation == nil })
}

// Find is the first few records that match, and whether there are more. The
// caller says whether the user may open the list at all.
func (s *Screen) Find(ctx context.Context, search string) ([]Hit, bool, error) {
	search = CleanSearch(search)
	if search == "" {
		return nil, false, nil
	}
	_, sort, desc := s.order("")
	name := s.Model.Title()
	title := Column{Column: spec.Column{Kind: spec.Text}, Field: name}
	var detail *Column
	query := records.Query{
		Scope: s.Visible(ctx), Columns: []string{name.Name}, Search: search,
		Sort: sort, Key: s.Model.Key.Name, Desc: desc, Engine: s.Engine, ByRank: true,
		Page: pagination.Page{Number: 1, Size: mostHits}, SkipTotal: true,
	}
	for i, c := range s.Columns {
		if c.Relation != nil {
			continue
		}
		if c.Searchable {
			query.SearchIn = append(query.SearchIn, c.Field.Name)
		}
		switch {
		case c.Field.Name == name.Name:
			title = c
		case c.Searchable && detail == nil:
			detail = &s.Columns[i]
			query.Columns = append(query.Columns, c.Field.Name)
		}
	}

	page, err := s.Source.List(ctx, query)
	if err != nil {
		return nil, false, err
	}
	hits := make([]Hit, len(page.Records))
	for i, record := range page.Records {
		value := reflect.ValueOf(record).Elem()
		hit := Hit{Key: keyOf(value, s.Model.Key)}
		if hit.Title = oneLine(ctx, title, value); hit.Title == "" {
			hit.Title = hit.Key
		}
		if detail != nil {
			hit.Detail = oneLine(ctx, *detail, value)
		}
		hits[i] = hit
	}

	return hits, page.More, nil
}

// oneLine is a list's cell as one line of text.
func oneLine(ctx context.Context, c Column, record reflect.Value) string {
	out := cell(ctx, c, record)
	switch {
	case out.Translate:
		return lang.Get(ctx, out.Label)
	case out.Label != "":
		return out.Label
	case out.Value != nil:
		return *out.Value
	default:
		return ""
	}
}
