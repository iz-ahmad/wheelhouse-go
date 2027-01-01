// Package records is the only place the panel starts a query, so that nothing
// it shows can skip a policy's scope.
package records

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Scope narrows a *model.Builder[T] to the records a user may see.
type Scope func(query any) any

// Everything leaves every record visible.
func Everything(query any) any {
	return query
}

// Source reads and writes one model's records. A record is a *T.
type Source interface {
	ModelType() reflect.Type
	// New is an empty record to fill.
	New() any
	// Find reads one record whole, and locks its row when lock is set. A record
	// the scope leaves out is not found.
	Find(ctx context.Context, scope Scope, key string, lock bool) (any, error)
	// Create inserts the record, then writes zeros: the zero values meant for
	// columns with a database default, which an insert leaves to the database.
	Create(ctx context.Context, record any, zeros db.Values) error
	Update(ctx context.Context, record any, values db.Values) error
	Delete(ctx context.Context, record any) error
	// Kept is the source of a model with a trash: its reads leave out the
	// records whose column, deleted_at, is set. Trash reads only those, and
	// WithTrash both, for naming a record that another one points at.
	Kept(column string) Source
	Trash() Source
	WithTrash() Source
	SetDeleted(ctx context.Context, record any, at *time.Time) error
	// Holds reports whether a record, whoever may see it, has the value in the
	// column, other than the record with the key except, unless that is nil.
	Holds(ctx context.Context, column string, value, except any) (bool, error)
	// Count is how many records q's scope allows and its narrow, which may be
	// nil, keeps, counted as its Total says.
	Count(ctx context.Context, q Query) (Counted, error)
	Changed(ctx context.Context)
	List(ctx context.Context, q Query) (Page, error)
	// Indexed reports whether the search engine holds any record.
	Indexed(ctx context.Context, engine string, columns []string) (bool, error)
	// Holding is the values of foreignKey that at least atLeast records within
	// the scope hold, as a query to compare a column with.
	Holding(ctx context.Context, scope Scope, foreignKey string, atLeast int) (*db.Query, error)
	// PerParent reads, for each of the values parents hold, the records the
	// relationship reaches within the scope: the first most of them in key
	// order, with the columns, and how many there are when most isn't one.
	PerParent(ctx context.Context, scope Scope, link meta.Link, parents []any, columns []string, most int) ([]Group, error)
	// Loaded is, for each of the records, the one its relationship of one
	// picks, or nil, with no policy applied.
	Loaded(ctx context.Context, records []any, relation string) ([]any, error)
	// Attach links the related records to a record through the relationship's
	// join table, adding a row only where there is none.
	Attach(ctx context.Context, record any, relation string, links map[any]db.Values) error
	// Detach removes the join rows of the related keys.
	Detach(ctx context.Context, record any, relation string, keys []any) (int64, error)
	// UpdateLink writes the join row of one related key.
	UpdateLink(ctx context.Context, record any, relation string, key any, values db.Values) error
	// Held is which of the related keys a parent's join table holds, by the key
	// written as text, whatever the relationship's scope says.
	Held(ctx context.Context, via Via, keys []any) (map[string]bool, error)
	// LinkRows reads the join rows the relationship reaches among those of the
	// related keys, each with its columns, by the key written as text. It is
	// the related model's to call, whose method a scope is. No policy applies.
	LinkRows(ctx context.Context, via Via, keys []any) (map[string]reflect.Value, error)
	// ByKeys reads the records whose column is one of keys.
	ByKeys(ctx context.Context, scope Scope, column string, columns []string, keys []any) ([]any, error)
	// Shape is the SQL a query's scope and narrow make, and the values they
	// bind.
	Shape(ctx context.Context, q Query) (string, []any, error)
	// Ordered reads the keys of what a query matches, in the list's order, at
	// most limit of them. It fails with [ErrSearchDown] when the engine does.
	Ordered(ctx context.Context, q Query, limit int) ([]any, error)
	// Keys reads the next records a query matches, at most limit of them, in
	// key order after the key after, which is nil at the start. Only their
	// keys are read. It fails with [ErrSearchDown] when the engine does.
	Keys(ctx context.Context, q Query, after any, limit int) ([]any, error)
	// Matching counts them, by the same rule, never from the cache and no
	// further than [MostCounted].
	Matching(ctx context.Context, q Query) (Counted, error)
	// Totals reads the totals of the columns over them.
	Totals(ctx context.Context, q Query, measures []Measure, units int) (Sums, error)
}

// Query is one page of a list. Every column name in it is the model's own,
// never text from a request.
type Query struct {
	Scope Scope
	// Narrow is a tab's query, applied inside the scope. Nil keeps everything.
	Narrow Scope
	// Matches must all hold.
	Matches []Match
	// Where must hold too, when set.
	Where *Where
	// Via keeps what a parent's relationship reaches, when set.
	Via *Via
	// Without leaves out what a parent's join table already links, when set.
	Without *Via
	// Columns are selected, and nothing else.
	Columns  []string
	Search   string
	SearchIn []string
	// Sort is a column. Key breaks its ties, so that pages don't overlap.
	Sort, Key string
	Desc      bool
	Page      pagination.Page
	Total     Counting
	// Cursors pages by Cursor instead of Page's number: the first page, or
	// the one a Page's Next or Previous names. Sort and Key can't hold NULL
	// then, and ByRank is ignored.
	Cursors bool
	Cursor  string
	// Most is where a capped count stops; zero means [MostCounted].
	Most int
	// Engine asks the search engine for candidates first.
	Engine string
	// ByRank puts the best match first, when the engine found them all.
	ByRank bool
}

// Page is what a Query found. Records holds a *T for each record.
type Page struct {
	Records []any
	// Total is nil when the query didn't count.
	Total *Counted
	More  bool
	// Previous and Next are the cursors of the pages beside this one, or "".
	Previous, Next string
	// Ranked says Records are in the engine's order.
	Ranked bool
	// Fallback says the engine didn't answer, so the text match did.
	Fallback bool
}

// Of reads T's records.
func Of[T any]() Source {
	return source[T]{}
}

type source[T any] struct {
	// trash is the column that says a record is in the trash, or "".
	trash string
	half  half
}

func (source[T]) ModelType() reflect.Type {
	return reflect.TypeFor[T]()
}

// Every read starts here. A scope's conditions are kept in parentheses, and
// its order is dropped so that sorting stays the panel's.
func (s source[T]) query(ctx context.Context, scope Scope) (*model.Builder[T], error) {
	if scope == nil {
		return nil, fmt.Errorf("wheelhouse: no scope for %s: a list needs a policy's Scope or AllRecords", s.ModelType())
	}

	// Before the scope, so that nothing in it can widen past the trash.
	q, err := s.read()
	if err != nil {
		return nil, err
	}

	return s.apply(ctx, q, scope, "policy for %s: Scope")
}

// narrowed is query with a tab and a relationship applied, neither of which
// can widen what the scope allows.
func (s source[T]) narrowed(ctx context.Context, q Query) (*model.Builder[T], error) {
	b, err := s.query(ctx, q.Scope)
	if err == nil && q.Narrow != nil {
		b, err = s.apply(ctx, b, q.Narrow, "tab for %s: its query")
	}
	if err == nil && q.Via != nil {
		b, err = s.reaching(ctx, b, *q.Via)
	}
	if err == nil && q.Without != nil {
		b, err = s.without(b, *q.Without)
	}

	return b, err
}

func (s source[T]) apply(ctx context.Context, q *model.Builder[T], change Scope, what string) (*model.Builder[T], error) {
	var failure error
	changed := q.Scope(func(q *model.Builder[T]) *model.Builder[T] {
		narrowed, ok := change(q).(*model.Builder[T])
		if !ok || narrowed == nil {
			failure = fmt.Errorf("wheelhouse: "+what+" returned nil: return the query it was given", s.ModelType())

			return q
		}

		return narrowed
	})
	if failure != nil {
		return nil, failure
	}
	// Some reads would drop the choice and every write does, so a record of
	// one database would be saved in another.
	if meta.PicksConnection(changed) {
		return nil, fmt.Errorf("wheelhouse: "+what+" picks a database with On, which the panel can't follow: it reads and writes everything on the database of the request's context. Remove On, or move the whole panel with db.Connection", s.ModelType())
	}

	return s.enclose(ctx, q, changed.Reorder())
}

// Conditions added to a union reach only its first query, so the records of one
// are taken by key.
func (s source[T]) enclose(ctx context.Context, base, changed *model.Builder[T]) (*model.Builder[T], error) {
	statement, _, err := changed.ToSQL(ctx)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading the query of %s: %w", s.ModelType(), err)
	}
	if !strings.Contains(statement, " union ") {
		return changed, nil
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}

	return base.WhereIn(described.Key.Name, changed.Select(described.Key.Name)), nil
}

func (s source[T]) Shape(ctx context.Context, q Query) (string, []any, error) {
	b, err := s.narrowed(ctx, q)
	if err != nil {
		return "", nil, err
	}
	// An expression reads related records through their own scopes.
	if q.Where != nil {
		described, err := meta.Of(s.ModelType())
		if err != nil {
			return "", nil, err
		}
		if b, err = narrowedBy(ctx, b, described.Table, *q.Where); err != nil {
			return "", nil, err
		}
	}

	return b.ToSQL(ctx)
}

// filtered is every record a query matches, in no order. It is what a list
// pages through and what a run over everything that matches walks. found is
// set when the engine named them all, best first.
func (s source[T]) filtered(ctx context.Context, q Query) (b *model.Builder[T], described *meta.Model, found []any, fallback bool, err error) {
	if b, err = s.narrowed(ctx, q); err != nil {
		return nil, nil, nil, false, err
	}
	if described, err = meta.Of(s.ModelType()); err != nil {
		return nil, nil, nil, false, err
	}
	b = matching(ctx, b, described.Table, q.Matches)
	if q.Where != nil {
		if b, err = narrowedBy(ctx, b, described.Table, *q.Where); err != nil {
			return nil, nil, nil, false, err
		}
	}
	if q.Search == "" || len(q.SearchIn) == 0 {
		return b, described, nil, false, nil
	}
	text := func(group *model.Builder[T]) *model.Builder[T] {
		for _, column := range q.SearchIn {
			group = group.OrWhereGroup(func(match *model.Builder[T]) *model.Builder[T] {
				return match.WhereContains(column, q.Search)
			})
		}

		return group
	}
	var keys []any
	if q.Engine != "" {
		keys, err = s.candidates(ctx, q.Engine, q.Search, q.SearchIn)
	}
	switch {
	case q.Engine == "":
		b = b.WhereGroup(text)
	case err != nil && ctx.Err() != nil:
		return nil, nil, nil, false, fmt.Errorf("wheelhouse: searching %s: %w", s.ModelType(), ctx.Err())
	case err != nil:
		laravel.Report(ctx, fmt.Errorf("wheelhouse: the search engine didn't answer for %s, so the database did: %w", s.ModelType(), err))
		fallback, b = true, b.WhereGroup(text)
	// Not the last word: an engine limits how many words the start of a
	// word can mean, and an index can be behind.
	case len(keys) == 0:
		b = b.WhereGroup(text)
	case len(keys) < mostCandidates:
		b, found = b.WhereIn(described.Key.Name, keys), keys
	default:
		b = b.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
			return group.WhereIn(described.Key.Name, keys).OrWhereGroup(text)
		})
	}

	return b, described, found, fallback, nil
}

func (s source[T]) List(ctx context.Context, q Query) (Page, error) {
	b, described, found, fallback, err := s.filtered(ctx, q)
	if err != nil {
		return Page{}, err
	}
	if found != nil && q.ByRank && !q.Cursors {
		return ranked(ctx, b, q, described.Key, found)
	}
	// Counted before the order is added, so a cached count is the same for
	// every sort.
	counting := b
	b = ordered(ctx, b, described, q)
	selected := b.Select(distinct(append([]string{q.Key}, q.Columns...))...)

	if q.Total == Exact && !q.Cursors {
		page, err := selected.Paginate[T](ctx, q.Page)
		if err != nil {
			return Page{}, err
		}

		return Page{Records: pointers(page.Items()), Total: &Counted{N: page.Total()}, More: page.HasMorePages(), Fallback: fallback}, nil
	}

	var out Page
	if q.Cursors {
		if out, err = after(ctx, selected, counting, described, q); err != nil {
			return Page{}, err
		}
	} else {
		page, err := selected.SimplePaginate[T](ctx, q.Page)
		if err != nil {
			return Page{}, err
		}
		out = Page{Records: pointers(page.Items()), More: page.HasMorePages()}
	}
	out.Fallback = fallback
	if q.Total != None {
		total, err := s.count(ctx, counting, described.Table, q.Total, q.Most)
		if err != nil {
			return Page{}, err
		}
		out.Total = &total
	}

	return out, nil
}

func (s source[T]) ByKeys(ctx context.Context, scope Scope, column string, columns []string, keys []any) ([]any, error) {
	q, err := s.query(ctx, scope)
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	found, err := q.WhereIn(column, keys).Select(distinct(append([]string{column}, columns...))...).Get[T](ctx)
	if err != nil {
		return nil, err
	}

	return pointers(found), nil
}

// RelatedByKeys reads the columns of a model that has no resource, and so no
// policy to apply.
func RelatedByKeys(ctx context.Context, t reflect.Type, column string, columns []string, keys []any) ([]any, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	described, err := meta.Of(t)
	if err != nil {
		return nil, err
	}
	found := reflect.New(reflect.SliceOf(t))
	err = db.Table(described.Table).
		Select(distinct(append([]string{column}, columns...))...).
		WhereIn(column, keys).
		GetInto(ctx, found.Interface())
	if err != nil {
		return nil, err
	}

	records := make([]any, found.Elem().Len())
	for i := range records {
		records[i] = found.Elem().Index(i).Addr().Interface()
	}

	return records, nil
}

func pointers[T any](records []T) []any {
	out := make([]any, len(records))
	for i := range records {
		out[i] = &records[i]
	}

	return out
}

func distinct(columns []string) []string {
	var out []string
	for _, column := range columns {
		if !slices.Contains(out, column) {
			out = append(out, column)
		}
	}

	return out
}
