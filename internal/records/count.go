package records

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// Counting says how a list's records are counted.
type Counting int

const (
	Exact Counting = iota
	// Cached keeps a count and the totals for a minute.
	Cached
	// Capped stops at [MostCounted].
	Capped
	None
)

// MostCounted is where a capped count stops.
const MostCounted = 10_000

// Counted is how many records there are. More says there are more than N.
type Counted struct {
	N    int
	More bool
}

const (
	keptFor = time.Minute
	// A mark of the panel's last write outlasts every count made before it. One
	// mark serves every table, since a scope or a cascade can reach into another.
	markedFor  = time.Hour
	changeMark = "wheelhouse:rows"
)

// A connection is told apart by its address, which means nothing in another
// process.
var process = rand.Text()

// count counts what b matches.
func (s source[T]) count(ctx context.Context, b *model.Builder[T], table string, how Counting, most int) (Counted, error) {
	switch how {
	case Capped:
		return upTo(ctx, b, most)
	case Cached:
		return remembered(ctx, b, table, "count", func() (Counted, error) {
			n, err := b.Count(ctx)

			return Counted{N: n}, err
		})
	}
	n, err := b.Count(ctx)

	return Counted{N: n}, err
}

func upTo[T any](ctx context.Context, b *model.Builder[T], most int) (Counted, error) {
	if most <= 0 {
		most = MostCounted
	}
	n, err := b.Limit(most + 1).Count(ctx)
	if err != nil {
		return Counted{}, err
	}

	return Counted{N: min(n, most), More: n > most}, nil
}

func (s source[T]) Count(ctx context.Context, q Query) (Counted, error) {
	b, err := s.narrowed(ctx, q.Scope, q.Narrow)
	if err != nil {
		return Counted{}, err
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return Counted{}, err
	}

	return s.count(ctx, b, described.Table, q.Total, q.Most)
}

// Changed starts every cached count afresh, once the transaction in ctx
// commits. The source's own writes do that themselves.
func (s source[T]) Changed(ctx context.Context) {
	described, err := meta.Of(s.ModelType())
	if err == nil {
		err = db.AfterCommit(ctx, func(ctx context.Context) error {
			if err := cache.Put(ctx, changeMark, rand.Text(), markedFor); err != nil {
				laravel.Report(ctx, fmt.Errorf("wheelhouse: the cache didn't note a change to %s, so a cached count of it may be a minute old: %w", described.Table, err))
			}

			return nil
		})
	}
	if err != nil {
		laravel.Report(ctx, fmt.Errorf("wheelhouse: noting a change to %s: %w", s.ModelType(), err))
	}
}

// remembered is what read said in the last minute about the same rows. A cache
// that fails is reported, and read runs.
func remembered[T, V any](ctx context.Context, b *model.Builder[T], table, what string, read func() (V, error)) (V, error) {
	var none V
	mark, _, err := cache.Get[string](ctx, changeMark)
	if err != nil {
		laravel.Report(ctx, fmt.Errorf("wheelhouse: reading the cache for %s: %w", table, err))

		return read()
	}
	statement, args, err := b.ToSQL(ctx)
	if err != nil {
		return none, fmt.Errorf("wheelhouse: reading the query of %s: %w", table, err)
	}
	key, ok := keyOf(append([]any{process, fmt.Sprintf("%p", db.From(ctx).Pool()), table, mark, what, statement}, args...))
	if !ok {
		return read()
	}

	kept, found, err := cache.Get[V](ctx, key)
	switch {
	case err != nil:
		laravel.Report(ctx, fmt.Errorf("wheelhouse: reading the cache for %s: %w", table, err))

		return read()
	case found:
		return kept, nil
	}
	value, err := read()
	if err != nil {
		return none, err
	}
	if err := cache.Put(ctx, key, value, keptFor); err != nil {
		laravel.Report(ctx, fmt.Errorf("wheelhouse: keeping a count of %s: %w", table, err))
	}

	return value, nil
}

// keyOf is a cache key that differs whenever a part's type or value does. It
// isn't ok with a part whose value it can't be sure of, and nothing is kept.
func keyOf(parts []any) (string, bool) {
	hash := sha256.New()
	for _, part := range parts {
		text, null, ok := told(part)
		if !ok {
			return "", false
		}
		// Each part with its length, so that two can't read as one.
		for _, piece := range []string{fmt.Sprintf("%T %t", part, null), text} {
			hash.Write(fmt.Appendf(nil, "%d:%s", len(piece), piece))
		}
	}

	return "wheelhouse:count:" + hex.EncodeToString(hash.Sum(nil)), true
}

// told is a bound value as text: what it holds, never where. null is apart
// from an empty text.
func told(part any) (text string, null, ok bool) {
	v := reflect.ValueOf(part)
	if !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil() {
		return "", true, true
	}
	if valuer, ok := part.(driver.Valuer); ok {
		value, err := valuer.Value()
		if err != nil {
			return "", false, false
		}
		if v = reflect.ValueOf(value); !v.IsValid() {
			return "", true, true
		}
	}
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return "", true, true
		}
		v = v.Elem()
	}
	if at, ok := v.Interface().(time.Time); ok {
		return at.Format(time.RFC3339Nano), false, true
	}
	switch {
	case v.Kind() == reflect.String:
		return v.String(), false, true
	case v.Kind() == reflect.Bool:
		return strconv.FormatBool(v.Bool()), false, true
	case v.CanInt():
		return strconv.FormatInt(v.Int(), 10), false, true
	case v.CanUint():
		return strconv.FormatUint(v.Uint(), 10), false, true
	case v.CanFloat():
		return strconv.FormatFloat(v.Float(), 'g', -1, 64), false, true
	case (v.Kind() == reflect.Slice || v.Kind() == reflect.Array) && v.Type().Elem().Kind() == reflect.Uint8:
		return fmt.Sprintf("%x", v.Interface()), false, true
	}

	return "", false, false
}

// A bound is a smallest or largest value, kept with its type.
type bound struct {
	Decimal *numeric.Decimal `json:",omitempty"`
	Single  *float32         `json:",omitempty"`
	Double  *float64         `json:",omitempty"`
	Date    *date.Date       `json:",omitempty"`
	Time    *time.Time       `json:",omitempty"`
}

func boundOf(value any) bound {
	switch value := value.(type) {
	case numeric.Decimal:
		return bound{Decimal: &value}
	case float32:
		return bound{Single: &value}
	case float64:
		return bound{Double: &value}
	case date.Date:
		return bound{Date: &value}
	case time.Time:
		return bound{Time: &value}
	}

	return bound{}
}

func (b bound) value() any {
	switch {
	case b.Decimal != nil:
		return *b.Decimal
	case b.Single != nil:
		return *b.Single
	case b.Double != nil:
		return *b.Double
	case b.Date != nil:
		return *b.Date
	case b.Time != nil:
		return *b.Time
	}

	return nil
}

type keptSummed struct {
	Unit     string
	Count    int64
	Sum      *numeric.Decimal
	Min, Max bound
}

// MarshalJSON keeps the types of Min and Max, for a cache.
func (s Summed) MarshalJSON() ([]byte, error) {
	return json.Marshal(keptSummed{Unit: s.Unit, Count: s.Count, Sum: s.Sum, Min: boundOf(s.Min), Max: boundOf(s.Max)})
}

// UnmarshalJSON reads what MarshalJSON wrote.
func (s *Summed) UnmarshalJSON(data []byte) error {
	var kept keptSummed
	if err := json.Unmarshal(data, &kept); err != nil {
		return err
	}
	*s = Summed{Unit: kept.Unit, Count: kept.Count, Sum: kept.Sum, Min: kept.Min.value(), Max: kept.Max.value()}

	return nil
}
