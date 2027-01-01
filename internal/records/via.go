package records

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Via keeps the records a parent's relationship reaches.
type Via struct {
	Link meta.Link
	// Value is the parent's value in Link.Local.
	Value any
}

// A condition on a value that isn't there would read the rows with none.
func absent(value any) bool {
	v := reflect.ValueOf(value)

	return !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil()
}

// reaching adds a relationship to a query. Each condition is one more that
// must hold, so nothing in it widens what the scope allows.
func (s source[T]) reaching(ctx context.Context, b *model.Builder[T], via Via) (*model.Builder[T], error) {
	link := via.Link
	if link.Related != s.ModelType() {
		return nil, fmt.Errorf("wheelhouse: a %s relationship of %s can't narrow a list of %s", link.Kind, link.Related, s.ModelType())
	}
	// A through relationship of one of many is a column, as the others are.
	if link.OfMany {
		return nil, fmt.Errorf("wheelhouse: a relationship that picks one of many %s records has no list of them", link.Related)
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	if absent(via.Value) {
		return b.WhereRaw("1 = 0"), nil
	}
	own := func(column string) string { return described.Table + "." + column }

	switch {
	case link.Join != nil:
		return s.joined(ctx, b, described, via)
	case link.Through != nil:
		return s.across(ctx, b, described, via)
	}
	b = b.Where(own(link.Remote), "=", via.Value)
	if link.Morph != nil {
		b = b.Where(own(link.Morph.Column), "=", link.Morph.Value)
	}

	return s.relationScope(ctx, b, link.Element, link.Scope)
}

// The join is inside the subquery, so that the relationship's scope can read
// the join table's columns.
func (s source[T]) joined(ctx context.Context, b *model.Builder[T], described *meta.Model, via Via) (*model.Builder[T], error) {
	inner, err := s.throughJoin(ctx, described, via)
	if err != nil {
		return nil, err
	}

	return b.WhereIn(described.Key.Name, inner.Select(described.Table+"."+described.Key.Name)), nil
}

// throughJoin reads the related records beside the parent's join rows, as far
// as the relationship's scope allows.
func (s source[T]) throughJoin(ctx context.Context, described *meta.Model, via Via) (*model.Builder[T], error) {
	link := via.Link
	table, key := link.Join.Table, described.Table+"."+described.Key.Name
	b := model.Query[T]().
		Join(table, table+"."+link.Join.Column, "=", key).
		Where(table+"."+link.Remote, "=", via.Value)
	if link.Morph != nil {
		b = b.Where(table+"."+link.Morph.Column, "=", link.Morph.Value)
	}

	return s.relationScope(ctx, b, link.Element, link.Scope)
}

func (s source[T]) across(ctx context.Context, b *model.Builder[T], described *meta.Model, via Via) (*model.Builder[T], error) {
	link, through := via.Link, via.Link.Through
	own := func(column string) string { return described.Table + "." + column }
	between := func(column string) string { return through.Table + "." + column }

	// The relationship's own scope may read the table it goes through, so
	// that table is joined where the scope is. Without one a subquery does,
	// which also lets a model go through its own table.
	if link.Scope == "" {
		inner := db.Table(through.Table).Where(between(link.Remote), "=", via.Value)
		if link.Morph != nil {
			inner = inner.Where(between(link.Morph.Column), "=", link.Morph.Value)
		}
		if through.Trash {
			inner = inner.WhereNull(between("deleted_at"))
		}
		b = b.WhereIn(through.Remote, inner.Select(between(through.Local)))
	} else {
		inner := model.Query[T]().
			Join(through.Table, between(through.Local), "=", own(through.Remote)).
			Where(between(link.Remote), "=", via.Value)
		if link.Morph != nil {
			inner = inner.Where(between(link.Morph.Column), "=", link.Morph.Value)
		}
		if through.Trash {
			inner = inner.WhereNull(between("deleted_at"))
		}
		inner, err := s.relationScope(ctx, inner, link.Element, link.Scope)
		if err != nil {
			return nil, err
		}
		key := described.Key.Name
		b = b.WhereIn(key, inner.Select(own(key)))
	}
	if through.Morph != nil {
		b = b.Where(own(through.Morph.Column), "=", through.Morph.Value)
	}
	return s.relationScope(ctx, b, through.Element, through.Scope)
}

// relationScope applies the method a relationship's tag names, as a scope of
// its own so that an alternative in it stays inside.
func (s source[T]) relationScope(ctx context.Context, b *model.Builder[T], element reflect.Type, name string) (*model.Builder[T], error) {
	if name == "" {
		return b, nil
	}
	// A join-row type has the method of the model it embeds.
	var method func(*model.Builder[T]) *model.Builder[T]
	if found := reflect.New(element).MethodByName(name); found.IsValid() {
		method, _ = found.Interface().(func(*model.Builder[T]) *model.Builder[T])
	}
	if method == nil {
		return nil, fmt.Errorf("wheelhouse: a relationship has scope=%s, so %s needs the method %[1]s(q *model.Builder[%s]) *model.Builder[%[3]s]", name, element.Name(), s.ModelType().Name())
	}

	return s.apply(ctx, b, func(q any) any { return method(q.(*model.Builder[T])) }, "a relationship of %s: its scope")
}

// Loaded is the record each parent's relationship of one picks, by the
// framework's rules, or nil. It applies no policy: look the record up again
// inside one before showing it.
func (s source[T]) Loaded(ctx context.Context, records []any, relation string) ([]any, error) {
	if len(records) == 0 {
		return nil, nil
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	r, ok := described.Relation(relation)
	if !ok {
		return nil, fmt.Errorf("wheelhouse: %s has no relationship %q", s.ModelType(), relation)
	}
	// The caller's records keep what they hold.
	copies := make([]T, len(records))
	for i, record := range records {
		parent, err := s.record(record)
		if err != nil {
			return nil, err
		}
		copies[i] = *parent
	}
	if err := model.LoadMany(ctx, copies, relation); err != nil {
		return nil, fmt.Errorf("wheelhouse: loading %s of %s: %w", relation, s.ModelType(), err)
	}
	found := make([]any, len(copies))
	for i := range copies {
		if related := reflect.ValueOf(&copies[i]).Elem().FieldByIndex(r.Index); related.Kind() == reflect.Pointer && !related.IsNil() {
			found[i] = related.Interface()
		}
	}

	return found, nil
}
