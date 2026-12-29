package records

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Measure is what to compute of one column: any of "sum", "avg", "min", "max"
// and "count". A count is always computed, and an average needs the sum.
type Measure struct {
	Column string
	// Unit is the column that says which currency each row is in, or "".
	Unit string
	Of   []string
}

// Sums are the totals of the rows a query matches.
type Sums struct {
	// Plain is by column, and Grouped by column with one total for each unit,
	// the most used first.
	Plain    map[string]Summed
	Grouped  map[string][]Summed
	Fallback bool
}

// Summed is the totals of one column. What has no value is nil.
type Summed struct {
	Unit  string
	Count int64
	Sum   *numeric.Decimal
	// Min and Max are a numeric.Decimal, float32, float64, date.Date or
	// time.Time.
	Min, Max any
}

// Totals reads them over the rows a List of q pages through: one statement for
// the columns without a unit, and one for each with it, of at most units rows.
func (s source[T]) Totals(ctx context.Context, q Query, measures []Measure, units int) (Sums, error) {
	b, described, _, fallback, err := s.filtered(ctx, q)
	if err != nil {
		return Sums{}, err
	}
	if b, err = s.once(ctx, b, described.Key.Name); err != nil {
		return Sums{}, err
	}
	read := func() (Sums, error) { return s.totalled(ctx, b, described, measures, units) }
	var out Sums
	if q.Total == Cached {
		out, err = remembered(ctx, b, described.Table, fmt.Sprintf("totals %q %d", measures, units), read)
	} else {
		out, err = read()
	}
	if err != nil {
		return Sums{}, err
	}
	out.Fallback = fallback

	return out, nil
}

func (s source[T]) totalled(ctx context.Context, b *model.Builder[T], described *meta.Model, measures []Measure, units int) (Sums, error) {
	out := Sums{Plain: map[string]Summed{}, Grouped: map[string][]Summed{}}
	var plain []Measure
	for _, m := range measures {
		if m.Unit == "" {
			plain = append(plain, m)

			continue
		}
		rows, err := summed(ctx, b, described, []Measure{m}, units)
		if err != nil {
			return Sums{}, err
		}
		out.Grouped[m.Column] = []Summed{}
		for _, row := range rows {
			out.Grouped[m.Column] = append(out.Grouped[m.Column], row[0])
		}
	}
	if len(plain) == 0 {
		return out, nil
	}
	rows, err := summed(ctx, b, described, plain, 0)
	if err != nil || len(rows) == 0 {
		return Sums{}, err
	}
	for i, m := range plain {
		out.Plain[m.Column] = rows[0][i]
	}

	return out, nil
}

// once makes a row of each record of b: a scope that groups, or that joins and
// asks for distinct rows, would otherwise be totalled by group or by joined row.
func (s source[T]) once(ctx context.Context, b *model.Builder[T], key string) (*model.Builder[T], error) {
	statement, _, err := b.ToSQL(ctx)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: reading the query of %s: %w", s.ModelType(), err)
	}
	if !strings.HasPrefix(statement, "select distinct ") && !strings.Contains(statement, " group by ") {
		return b, nil
	}

	return model.Query[T]().WhereIn(key, b.Select(key)), nil
}

// summed reads one row of totals, or with a unit one row for each of its
// values. The one measure with a unit is measures[0].
func summed[T any](ctx context.Context, b *model.Builder[T], described *meta.Model, measures []Measure, units int) ([][]Summed, error) {
	dialect := db.From(ctx).Dialect()
	quoted := func(column string) string { return dialect.Quote(described.Table + "." + column) }

	query := b.Select()
	var fields []reflect.StructField
	read := func(name, expression string, target any) {
		query = query.SelectRaw(expression + " as " + name)
		fields = append(fields, reflect.StructField{
			Name: strings.ToUpper(name), Type: reflect.TypeOf(target), Tag: reflect.StructTag(`db:"` + name + `"`),
		})
	}
	unit := measures[0].Unit
	if unit != "" {
		read("u", quoted(unit), (*string)(nil))
	}
	for i, m := range measures {
		column, ok := described.Column(m.Column)
		if !ok {
			return nil, fmt.Errorf("wheelhouse: %s has no column %q to total", described.Type, m.Column)
		}
		n := strconv.Itoa(i)
		read("c"+n, "count("+quoted(m.Column)+")", int64(0))

		single := column.Family == meta.Number && float(column.Type)
		// SQLite holds a decimal as a float too.
		inexact := single || column.Family == meta.Decimal && dialect == db.SQLite
		var value any
		switch {
		case single:
			value = (*float64)(nil)
		case column.Family == meta.Number || column.Family == meta.Decimal:
			value = (*numeric.Decimal)(nil)
		case column.Family == meta.Date:
			value = (*date.Date)(nil)
		case column.Family == meta.DateTime:
			value = (*time.Time)(nil)
		default:
			continue
		}
		added := slices.Contains(m.Of, "sum") || slices.Contains(m.Of, "avg")
		if added && (column.Family == meta.Number || column.Family == meta.Decimal) {
			sum := any((*numeric.Decimal)(nil))
			if inexact {
				sum = (*float64)(nil)
			}
			read("s"+n, "sum("+quoted(m.Column)+")", sum)
		}
		if slices.Contains(m.Of, "min") {
			read("n"+n, "min("+quoted(m.Column)+")", value)
		}
		if slices.Contains(m.Of, "max") {
			read("x"+n, "max("+quoted(m.Column)+")", value)
		}
	}
	if unit != "" {
		query = query.WhereNotNull(described.Table + "." + measures[0].Column).
			GroupBy(described.Table + "." + unit).
			OrderByRaw("count(" + quoted(measures[0].Column) + ") desc").
			OrderByRaw(quoted(unit)).
			Limit(units)
	}

	rows := reflect.New(reflect.SliceOf(reflect.StructOf(fields)))
	if err := query.GetInto(ctx, rows.Interface()); err != nil {
		return nil, fmt.Errorf("wheelhouse: totalling %s: %w", described.Type, err)
	}

	out := make([][]Summed, rows.Elem().Len())
	for r := range out {
		row := rows.Elem().Index(r)
		at := func(name string) any {
			field := row.FieldByName(name)
			if !field.IsValid() || field.Kind() == reflect.Pointer && field.IsNil() {
				return nil
			}

			return reflect.Indirect(field).Interface()
		}
		out[r] = make([]Summed, len(measures))
		for i, m := range measures {
			n := strconv.Itoa(i)
			column, _ := described.Column(m.Column)
			total := &out[r][i]
			total.Count, _ = at("C" + n).(int64)
			if u, ok := at("U").(string); ok {
				total.Unit = u
			}
			switch sum := at("S" + n).(type) {
			case numeric.Decimal:
				total.Sum = &sum
			case float64:
				total.Sum = rounded(sum)
			}
			total.Min, total.Max = sized(at("N"+n), column.Type), sized(at("X"+n), column.Type)
		}
	}

	return out, nil
}

func float(t reflect.Type) bool {
	kind := meta.ValueType(t).Kind()

	return kind == reflect.Float32 || kind == reflect.Float64
}

// A float's sum carries the noise of adding: 0.1+0.2 is 0.30000000000000004.
func rounded(sum float64) *numeric.Decimal {
	text := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(sum, 'f', 6, 64), "0"), ".")
	// A sum too large to be a number stays unsaid.
	value, err := numeric.Parse(text)
	if err != nil {
		return nil
	}

	return &value
}

// A single-precision value is written with the digits it has.
func sized(value any, t reflect.Type) any {
	if f, ok := value.(float64); ok && meta.ValueType(t).Kind() == reflect.Float32 {
		return float32(f)
	}

	return value
}
