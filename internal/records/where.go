package records

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Where is one node of an expression: a group when it has no Test. A group
// holds when all of its parts do, or with Any when one of them does.
type Where struct {
	Any  bool
	Of   []Where
	Test *Test
}

// Like is where a text has to be found in a value.
type Like string

const (
	Contains Like = "contains"
	Starts   Like = "starts"
	Ends     Like = "ends"
	Same     Like = "same"
)

// Test is one condition. It matches the values of In or a range, the Text,
// no value with Null, or a count of related records with Held.
type Test struct {
	Match
	// Not keeps what the condition leaves out, rows with no value among it.
	Not  bool
	Text string
	Like Like
	// Null matches no value, and for a Textual column empty text too.
	Null, Textual bool
	Held          *Held
}

// Held keeps the records that at least AtLeast, and at most AtMost, records of
// By within Scope point at, from their ForeignKey to the Column.
type Held struct {
	By         Source
	Scope      Scope
	ForeignKey string
	AtLeast    int
	AtMost     *int
}

// An expression is compiled into groups, so that nothing in it reaches past the
// scope it is added to.
type compiler[T any] struct {
	ctx     context.Context
	table   string
	dialect db.Dialect
	failure error
}

func (c *compiler[T]) add(b *model.Builder[T], w Where) *model.Builder[T] {
	switch {
	case w.Test != nil:
		return c.test(b, *w.Test)
	case len(w.Of) == 0:
		return b.WhereRaw("1 = 0")
	}
	for _, part := range w.Of {
		group := func(g *model.Builder[T]) *model.Builder[T] { return c.add(g, part) }
		if w.Any {
			b = b.OrWhereGroup(group)
		} else {
			b = b.WhereGroup(group)
		}
	}

	return b
}

// anyOf joins conditions with or.
func (c *compiler[T]) anyOf(b *model.Builder[T], conditions ...func(*model.Builder[T]) *model.Builder[T]) *model.Builder[T] {
	for _, condition := range conditions {
		b = b.OrWhereGroup(condition)
	}

	return b
}

func (c *compiler[T]) column(name string) string {
	return c.dialect.Quote(c.table + "." + name)
}

func (c *compiler[T]) raw(sql string, args ...any) func(*model.Builder[T]) *model.Builder[T] {
	return func(b *model.Builder[T]) *model.Builder[T] { return b.WhereRaw(sql, args...) }
}

func (c *compiler[T]) test(b *model.Builder[T], t Test) *model.Builder[T] {
	column := c.column(t.Column)
	none := c.raw(column + " is null")
	switch {
	case t.Held != nil:
		return c.held(b, t)
	case t.Null:
		switch {
		case !t.Textual && t.Not:
			return b.WhereRaw(column + " is not null")
		case !t.Textual:
			return none(b)
		case t.Not:
			return b.WhereRaw("("+column+" is not null and "+column+" <> ?)", "")
		default:
			return c.anyOf(b, none, c.raw(column+" = ?", ""))
		}
	case t.Like != "":
		matches := c.like(column, t)
		if t.Not {
			return c.anyOf(b, none, matches)
		}

		return matches(b)
	case !t.Not:
		return matching(c.ctx, b, c.table, []Match{t.Match})
	case t.In != nil:
		marks := strings.Repeat(", "+c.mark(t.In...), len(t.In))[2:]

		return c.anyOf(b, none, c.raw(column+" not in ("+marks+")", t.In...))
	}
	// Outside a range: below its start, or past its end.
	outside := []func(*model.Builder[T]) *model.Builder[T]{none}
	for _, bound := range []struct {
		operator string
		value    any
	}{{"<", t.From}, {">", t.To}, {">=", t.Before}} {
		if bound.value != nil {
			outside = append(outside, c.raw(column+" "+bound.operator+" "+c.mark(bound.value), bound.value))
		}
	}

	return c.anyOf(b, outside...)
}

// mark is a placeholder for the values, compared as matching does.
func (c *compiler[T]) mark(values ...any) string {
	if c.dialect == db.Postgres && whole(values...) {
		return "cast(? as bigint)"
	}

	return "?"
}

var likes = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// The text is matched as written, ignoring case as a search does. The escape
// character is one that no database reads inside a string.
func (c *compiler[T]) like(column string, t Test) func(*model.Builder[T]) *model.Builder[T] {
	pattern := likes.Replace(t.Text)
	switch t.Like {
	case Contains:
		pattern = "%" + pattern + "%"
	case Starts:
		pattern += "%"
	case Ends:
		pattern = "%" + pattern
	}
	not := ""
	if t.Not {
		not = "not "
	}

	return c.raw("lower("+column+") "+not+"like lower(?) escape '!'", pattern)
}

func (c *compiler[T]) held(b *model.Builder[T], t Test) *model.Builder[T] {
	h := t.Held
	// The records that at least n of the related ones point at.
	among := func(b *model.Builder[T], not bool, n int) *model.Builder[T] {
		keys, err := h.By.Holding(c.ctx, h.Scope, h.ForeignKey, n)
		if err != nil {
			c.failure = err

			return b.WhereRaw("1 = 0")
		}
		if not {
			return b.WhereNotIn(t.Column, keys)
		}

		return b.WhereIn(t.Column, keys)
	}
	if !t.Not {
		if h.AtLeast > 0 {
			b = among(b, false, h.AtLeast)
		}
		if h.AtMost != nil {
			b = among(b, true, *h.AtMost+1)
		}
		if h.AtLeast == 0 && h.AtMost == nil {
			b = b.WhereRaw("1 = 1")
		}

		return b
	}

	var outside []func(*model.Builder[T]) *model.Builder[T]
	if h.AtLeast > 0 {
		outside = append(outside, c.raw(c.column(t.Column)+" is null"), func(b *model.Builder[T]) *model.Builder[T] {
			return among(b, true, h.AtLeast)
		})
	}
	if h.AtMost != nil {
		outside = append(outside, func(b *model.Builder[T]) *model.Builder[T] { return among(b, false, *h.AtMost+1) })
	}
	if len(outside) == 0 {
		return b.WhereRaw("1 = 0")
	}

	return c.anyOf(b, outside...)
}

// narrowedBy adds the expression to a query as one group.
func narrowedBy[T any](ctx context.Context, b *model.Builder[T], table string, w Where) (*model.Builder[T], error) {
	c := &compiler[T]{ctx: ctx, table: table, dialect: db.From(ctx).Dialect()}
	b = b.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] { return c.add(g, w) })

	return b, c.failure
}

// Holding is the values of foreignKey that at least atLeast records within the
// scope hold, as a query to compare a column with.
func (s source[T]) Holding(ctx context.Context, scope Scope, foreignKey string, atLeast int) (*db.Query, error) {
	q, err := s.query(ctx, scope)
	if err != nil {
		return nil, err
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return nil, err
	}
	if _, ok := described.Column(foreignKey); !ok {
		return nil, fmt.Errorf("wheelhouse: %s has no column %q to count by", s.ModelType(), foreignKey)
	}
	q = q.WhereNotNull(foreignKey).GroupBy(foreignKey)
	if atLeast > 1 {
		key := db.From(ctx).Dialect().Quote(described.Table + "." + described.Key.Name)
		q = q.HavingRaw("count(distinct "+key+") >= ?", atLeast)
	}

	return q.Select(foreignKey), nil
}
