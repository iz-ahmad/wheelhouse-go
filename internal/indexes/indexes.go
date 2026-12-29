// Package indexes finds the indexes a large table lacks for the ways its list
// sorts and filters it. It only reads and never changes a database.
package indexes

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Large is how many rows a table has before a missing index is worth saying.
const large = 10_000

const trashColumn = "deleted_at"

// Need is a column a list asks the database to find rows by. Behind says an
// index that has it right after deleted_at serves it too.
type Need struct {
	Column, Why string
	Behind      bool
}

// Advice is an index a table lacks, and the line of a migration that adds it.
type Advice struct{ Table, Column, Why, Line string }

// Needs are the columns s sorts and filters by, each once. A select or a yes/no
// filter has too few values for an index to help, a search matches inside the
// text, and the key always has one.
func Needs(s *screens.Screen, on records.Indexing) []Need {
	var out []Need
	behind := s.Trash && on.Behind
	add := func(column, why string) {
		if column != "" && column != s.Model.Key.Name && !slices.ContainsFunc(out, func(n Need) bool { return n.Column == column }) {
			out = append(out, Need{column, why, behind})
		}
	}
	sorts := func(c meta.Column) {
		if on.Empties || !c.Nullable {
			add(c.Name, "sorting")
		}
	}

	sort := strings.TrimPrefix(s.Sort, "-")
	if amount, _, money := s.Model.Money(sort); money {
		sorts(amount)
	} else if c, ok := s.Model.Column(sort); ok {
		sorts(c)
	}
	for _, c := range s.Columns {
		if c.Sortable && c.Relation == nil {
			sorts(c.Field)
		}
	}
	for _, f := range s.Filters {
		switch f.Kind {
		case spec.BelongsToFilter, spec.DateRangeFilter, spec.NumberRangeFilter:
			add(f.Column.Name, "filtering")
		}
	}
	if s.Trash && on.Trash {
		out = append(out, Need{Column: trashColumn, Why: "the trash"})
	}

	return out
}

// Asked are the needs of one request: the sort, the filters it named, and the
// trash when it looks there.
func Asked(s *screens.Screen, on records.Indexing, sort string, filters []string, trash bool) []Need {
	name := strings.TrimPrefix(sort, "-")
	used := []string{name}
	if at := slices.IndexFunc(s.Columns, func(c screens.Column) bool { return c.Name == name && c.Relation == nil }); at >= 0 {
		used[0] = s.Columns[at].Field.Name
	}
	if amount, _, money := s.Model.Money(name); money {
		used[0] = amount.Name
	}
	for _, f := range s.Filters {
		if slices.Contains(filters, f.Name) {
			used = append(used, f.Column.Name)
		}
	}
	if trash {
		used = append(used, trashColumn)
	}

	return slices.DeleteFunc(Needs(s, on), func(n Need) bool { return !slices.Contains(used, n.Column) })
}

// Missing is the needs no index in have serves. An index serves the column it
// starts with and, for a need that says so, the one after deleted_at.
func Missing(table string, needs []Need, have [][]string) []Advice {
	served := func(n Need) bool {
		return slices.ContainsFunc(have, func(columns []string) bool {
			return len(columns) > 0 && strings.EqualFold(columns[0], n.Column) ||
				n.Behind && len(columns) > 1 && strings.EqualFold(columns[0], trashColumn) && strings.EqualFold(columns[1], n.Column)
		})
	}
	var out []Advice
	for _, n := range needs {
		if !served(n) && !slices.ContainsFunc(out, func(a Advice) bool { return a.Column == n.Column }) {
			out = append(out, Advice{Table: table, Column: n.Column, Why: n.Why, Line: fmt.Sprintf("t.Index(%q)", n.Column)})
		}
	}

	return out
}

// Words says what advice about one table lacks, and how to add it.
func Words(advice []Advice) (what, fix string) {
	whys := make([]string, len(advice))
	lines := make([]string, len(advice))
	for i, a := range advice {
		lines[i] = a.Line
		if whys[i] = a.Why + " by " + a.Column; a.Why == "the trash" {
			whys[i] = a.Why
		}
	}

	return fmt.Sprintf("has over 10,000 rows and no index for %s.", strings.Join(whys, ", ")),
		"Add to a migration: " + strings.Join(lines, ", ")
}

// Large reports whether the table has more than 10,000 rows.
func Large(ctx context.Context, table string) (bool, error) {
	return records.MoreRows(ctx, table, large)
}
