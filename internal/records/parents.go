package records

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Group is the records one parent's relationship reaches.
type Group struct {
	Records []any
	Total   int
}

func (s source[T]) PerParent(ctx context.Context, scope Scope, link meta.Link, parents []any, columns []string, most int) ([]Group, error) {
	if link.Related != s.ModelType() {
		return nil, fmt.Errorf("wheelhouse: a %s relationship of %s can't read %s", link.Kind, link.Related, s.ModelType())
	}
	var held []any
	for _, parent := range parents {
		if !absent(parent) {
			held = append(held, parent)
		}
	}
	groups := make([]Group, len(parents))
	if len(held) == 0 {
		return groups, nil
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	key := described.Table + "." + described.Key.Name

	allowed, err := s.query(ctx, scope)
	if err != nil {
		return nil, err
	}
	b, parent, err := s.reachingAll(ctx, link, held)
	if err != nil {
		return nil, err
	}
	pairs := b.WhereIn(key, allowed.Select(described.Key.Name)).Select(described.Key.Name).
		Reselect(parent+" as link_parent", key+" as link_key").Distinct()
	totals := map[string]int{}
	if most > 1 {
		counted := db.TableSub(pairs, "link_pairs").Select("link_parent").SelectRaw("count(*) as link_total").GroupBy("link_parent")
		err = scan(ctx, counted, map[string]reflect.Type{"link_parent": reflect.TypeOf(held[0]), "link_total": reflect.TypeFor[int64]()},
			func(row map[string]reflect.Value) {
				totals[fmt.Sprint(row["link_parent"])] = int(row["link_total"].Int())
			})
		if err != nil {
			return nil, fmt.Errorf("wheelhouse: counting %s: %w", s.ModelType(), err)
		}
	}

	of := map[string][]string{}
	var keys []any
	seen := map[string]bool{}
	err = scan(ctx, pairs.OrderBy(key).Limit(most).LimitPer(parent),
		map[string]reflect.Type{"link_parent": reflect.TypeOf(held[0]), "link_key": described.Key.Type},
		func(row map[string]reflect.Value) {
			holder, found := fmt.Sprint(row["link_parent"]), fmt.Sprint(row["link_key"])
			of[holder] = append(of[holder], found)
			if !seen[found] {
				seen[found] = true
				keys = append(keys, row["link_key"].Interface())
			}
		})
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading %s: %w", s.ModelType(), err)
	}
	read, err := s.ByKeys(ctx, scope, described.Key.Name, columns, keys)
	if err != nil {
		return nil, err
	}
	records := map[string]any{}
	for _, record := range read {
		records[fmt.Sprint(reflect.ValueOf(record).Elem().FieldByIndex(described.Key.Index))] = record
	}
	for i, value := range parents {
		if absent(value) {
			continue
		}
		holder := fmt.Sprint(value)
		groups[i].Total = totals[holder]
		for _, found := range of[holder] {
			if record, ok := records[found]; ok {
				groups[i].Records = append(groups[i].Records, record)
			}
		}
	}

	return groups, nil
}

// reachingAll is the related records of several parents, and the column that
// says whose each one is.
func (s source[T]) reachingAll(ctx context.Context, link meta.Link, parents []any) (*model.Builder[T], string, error) {
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, "", err
	}
	own := func(column string) string { return described.Table + "." + column }
	b := model.Query[T]()
	holder := described.Table
	switch {
	case link.Join != nil:
		holder = link.Join.Table
		b = b.Join(holder, holder+"."+link.Join.Column, "=", own(described.Key.Name))
	case link.Through != nil:
		through := link.Through
		holder = through.Table
		b = b.Join(holder, holder+"."+through.Local, "=", own(through.Remote))
		if through.Trash {
			b = b.WhereNull(holder + ".deleted_at")
		}
		if through.Morph != nil {
			b = b.Where(own(through.Morph.Column), "=", through.Morph.Value)
		}
		if b, err = s.relationScope(ctx, b, through.Element, through.Scope); err != nil {
			return nil, "", err
		}
	}
	parent := holder + "." + link.Remote
	b = b.WhereIn(parent, parents)
	if link.Morph != nil {
		b = b.Where(holder+"."+link.Morph.Column, "=", link.Morph.Value)
	}
	b, err = s.relationScope(ctx, b, link.Element, link.Scope)

	return b, parent, err
}

// scan reads rows into values of the types, which only the run knows.
func scan(ctx context.Context, q *db.Query, columns map[string]reflect.Type, each func(map[string]reflect.Value)) error {
	names := make([]string, 0, len(columns))
	fields := make([]reflect.StructField, 0, len(columns))
	for name, t := range columns {
		names = append(names, name)
		fields = append(fields, reflect.StructField{
			Name: "F" + fmt.Sprint(len(fields)), Type: t, Tag: reflect.StructTag(`db:"` + name + `"`),
		})
	}
	rows := reflect.New(reflect.SliceOf(reflect.StructOf(fields)))
	if err := q.GetInto(ctx, rows.Interface()); err != nil {
		return err
	}
	for i := range rows.Elem().Len() {
		row := map[string]reflect.Value{}
		for at, name := range names {
			row[name] = rows.Elem().Index(i).Field(at)
		}
		each(row)
	}

	return nil
}
