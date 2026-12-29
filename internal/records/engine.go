package records

import (
	"context"
	"reflect"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/search"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

const (
	// Past this many, an answer may be cut short, so the text match joins it.
	mostCandidates = 1000
	engineTimeout  = 2 * time.Second
)

// candidates are the keys an engine finds in columns, best first, at most mostCandidates.
func (source[T]) candidates(ctx context.Context, engine, terms string, columns []string) ([]any, error) {
	ctx, cancel := context.WithTimeout(ctx, engineTimeout)
	defer cancel()

	options, err := engineOptions(engine, reflect.TypeFor[T](), columns)
	if err != nil {
		return nil, err
	}

	return search.Query[T](terms).Options(options).Limit(mostCandidates).Keys(ctx)
}

// Indexed sends an empty search as a list would send a real one, so an index
// that lags the columns doesn't pass.
func (source[T]) Indexed(ctx context.Context, engine string, columns []string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, engineTimeout)
	defer cancel()

	options, err := engineOptions(engine, reflect.TypeFor[T](), columns)
	if err != nil {
		return false, err
	}
	keys, err := search.Query[T]("").Options(options).Limit(1).Keys(ctx)

	return len(keys) > 0, err
}

// Every word has to match, only in the columns the panel shows as searchable,
// and only the keys come back: whole records would be megabytes.
func engineOptions(engine string, t reflect.Type, columns []string) (map[string]any, error) {
	described, err := meta.Of(t)
	if err != nil {
		return nil, err
	}
	if engine == "meilisearch" {
		return map[string]any{
			"matchingStrategy":     "all",
			"attributesToSearchOn": columns,
			"attributesToRetrieve": []string{described.Key.Name},
		}, nil
	}
	weights := make([]string, len(columns))
	for i, name := range columns {
		c, _ := described.Column(name)
		weights[i] = weight(t.FieldByIndex(c.Index).Tag.Get("search"))
	}

	return map[string]any{
		"drop_tokens_threshold": 0,
		// Its default looks at a few of the words a prefix can mean.
		"max_candidates":   10000,
		"include_fields":   "id",
		"query_by":         strings.Join(columns, ","),
		"query_by_weights": strings.Join(weights, ","),
	}, nil
}

func weight(tag string) string {
	for option := range strings.SplitSeq(tag, ",") {
		if n, ok := strings.CutPrefix(strings.TrimSpace(option), "weight="); ok {
			return n
		}
	}

	return "1"
}

// ranked is a page in the engine's order, of the candidates b leaves visible.
func ranked[T any](ctx context.Context, b *model.Builder[T], q Query, key meta.Column, keys []any) (Page, error) {
	keyOf := func(record *T) any {
		return reflect.ValueOf(record).Elem().FieldByIndex(key.Index).Interface()
	}
	visible, err := b.Select(q.Key).Get[T](ctx)
	if err != nil {
		return Page{}, err
	}
	seen := make(map[any]bool, len(visible))
	for i := range visible {
		seen[keyOf(&visible[i])] = true
	}
	order := make([]any, 0, len(visible))
	for _, k := range keys {
		if seen[k] {
			order = append(order, k)
			delete(seen, k)
		}
	}

	total := len(order)
	from := min(q.Page.Offset(), total)
	to := min(from+max(q.Page.Size, 1), total)
	page := Page{Ranked: true, More: to < total}
	// The engine named them all, so counting them costs nothing.
	if q.Total != None {
		page.Total = &Counted{N: total}
	}
	if from == to {
		return page, nil
	}

	records, err := b.WhereIn(q.Key, order[from:to]).Select(distinct(append([]string{q.Key}, q.Columns...))...).Get[T](ctx)
	if err != nil {
		return Page{}, err
	}
	byKey := make(map[any]*T, len(records))
	for i := range records {
		byKey[keyOf(&records[i])] = &records[i]
	}
	for _, k := range order[from:to] {
		if record, ok := byKey[k]; ok {
			page.Records = append(page.Records, record)
		}
	}

	return page, nil
}
