package records

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

func (s source[T]) Attach(ctx context.Context, record any, relation string, links map[any]db.Values) error {
	parent, err := s.record(record)
	if err != nil {
		return err
	}
	_, err = model.AttachMissingWith(ctx, parent, links, relation)

	return err
}

func (s source[T]) Detach(ctx context.Context, record any, relation string, keys []any) (int64, error) {
	parent, err := s.record(record)
	if err != nil || len(keys) == 0 {
		return 0, err
	}

	return model.DetachFrom(ctx, parent, relation, keys...)
}

func (s source[T]) UpdateLink(ctx context.Context, record any, relation string, key any, values db.Values) error {
	parent, err := s.record(record)
	if err != nil {
		return err
	}

	return model.UpdateJoinRow(ctx, parent, key, values, relation)
}

// A column of a join row, beside the related key it links.
type linkValue[V any] struct {
	Key   string `db:"link_key"`
	Value V      `db:"link_value"`
}

func (s source[T]) Held(ctx context.Context, via Via, keys []any) (map[string]bool, error) {
	link := via.Link
	if link.Join == nil {
		return nil, fmt.Errorf("wheelhouse: a %s relationship has no join rows", link.Kind)
	}
	held := map[string]bool{}
	if len(keys) == 0 || absent(via.Value) {
		return held, nil
	}
	rows, err := joinRows(via).WhereIn(link.Join.Column, keys).Select(link.Join.Column + " as link_key").Get[linkValue[*string]](ctx)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading %s: %w", link.Join.Table, err)
	}
	for _, row := range rows {
		held[row.Key] = true
	}

	return held, nil
}

func (s source[T]) LinkRows(ctx context.Context, via Via, keys []any) (map[string]reflect.Value, error) {
	link := via.Link
	if link.Join == nil || link.Related != s.ModelType() {
		return nil, fmt.Errorf("wheelhouse: %s holds no join rows of a %s relationship to %s", s.ModelType(), link.Kind, link.Related)
	}
	found := map[string]reflect.Value{}
	if len(keys) == 0 || absent(via.Value) {
		return found, nil
	}
	query, err := s.reachedRows(ctx, via, keys, "")
	if err != nil {
		return nil, err
	}
	reached, err := query.Get[linkValue[*string]](ctx)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading %s: %w", link.Join.Table, err)
	}
	var columns []meta.Column
	if link.Join.Row != nil {
		described, err := meta.Row(link.Join.Row)
		if err != nil {
			return nil, err
		}
		columns = described.Columns
	}
	for _, row := range reached {
		var value reflect.Value
		if link.Join.Row != nil {
			value = reflect.New(link.Join.Row).Elem()
		}
		found[row.Key] = value
	}
	for _, column := range columns {
		if column.Secret || column.Hidden || column.Family == meta.Other || column.Name == link.Remote || column.Name == link.Join.Column {
			continue
		}
		// One query a column, each value read by the framework as its type.
		query, err := s.reachedRows(ctx, via, keys, column.Name)
		if err != nil {
			return nil, err
		}
		if err := readColumn(ctx, query, column, found); err != nil {
			return nil, fmt.Errorf("wheelhouse: reading %s.%s: %w", link.Join.Table, column.Name, err)
		}
	}

	return found, nil
}

// reachedRows selects the key of each join row the relationship reaches among
// keys, with one of its columns when named.
func (s source[T]) reachedRows(ctx context.Context, via Via, keys []any, column string) (*db.Query, error) {
	link := via.Link
	own := func(name string) string { return link.Join.Table + "." + name }
	selected := []string{own(link.Join.Column) + " as link_key"}
	if column != "" {
		selected = append(selected, own(column)+" as link_value")
	}
	if link.Scope == "" {
		return joinRows(via).WhereIn(link.Join.Column, keys).Select(selected...), nil
	}
	// The scope may read the related table, so it is joined.
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	b, err := s.throughJoin(ctx, described, via)
	if err != nil {
		return nil, err
	}

	return b.WhereIn(own(link.Join.Column), keys).Select(selected...), nil
}

// joinRows are the parent's in the join table.
func joinRows(via Via) *db.Query {
	link := via.Link
	q := db.Table(link.Join.Table).Where(link.Remote, "=", via.Value)
	if link.Morph != nil {
		q = q.Where(link.Morph.Column, "=", link.Morph.Value)
	}

	return q
}

// without leaves out what the join table links to the parent, in or out of
// the relationship's scope: a second row for it would be refused.
func (s source[T]) without(b *model.Builder[T], via Via) (*model.Builder[T], error) {
	link := via.Link
	if link.Join == nil || link.Related != s.ModelType() {
		return nil, fmt.Errorf("wheelhouse: a %s relationship of %s can't narrow a list of %s", link.Kind, link.Related, s.ModelType())
	}
	if absent(via.Value) {
		return b, nil
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	// NOT IN a list with a NULL in it matches nothing.
	linked := joinRows(via).WhereNotNull(link.Join.Column).Select(link.Join.Column)

	return b.WhereNotIn(described.Table+"."+described.Key.Name, linked), nil
}

var (
	timeValue    = reflect.TypeFor[time.Time]()
	dateValue    = reflect.TypeFor[date.Date]()
	decimalValue = reflect.TypeFor[numeric.Decimal]()
)

// readColumn fills one column of the rows in found.
func readColumn(ctx context.Context, q *db.Query, column meta.Column, found map[string]reflect.Value) error {
	switch t := meta.ValueType(column.Type); {
	case t == timeValue:
		return readAs[time.Time](ctx, q, column, found)
	case t == dateValue:
		return readAs[date.Date](ctx, q, column, found)
	case t == decimalValue:
		return readAs[numeric.Decimal](ctx, q, column, found)
	case t.Kind() == reflect.Bool:
		return readAs[bool](ctx, q, column, found)
	case t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64:
		return readAs[float64](ctx, q, column, found)
	case slices.Contains(integers, t.Kind()):
		return readAs[int64](ctx, q, column, found)
	default:
		return readAs[string](ctx, q, column, found)
	}
}

var integers = []reflect.Kind{
	reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
	reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
}

func readAs[V any](ctx context.Context, q *db.Query, column meta.Column, found map[string]reflect.Value) error {
	rows, err := q.Get[linkValue[*V]](ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if into, ok := found[row.Key]; ok && row.Value != nil {
			if err := meta.Set(meta.FieldAt(into, column), reflect.ValueOf(*row.Value)); err != nil {
				return err
			}
		}
	}

	return nil
}
