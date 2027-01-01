package screens

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

const (
	// MostQueued is the most records a run on the queue holds.
	MostQueued = 100_000
	// What a run keeps of the request has to fit a TEXT column.
	longestKept = 60_000
)

// Asked is which records a run over all that match works through, as it is
// kept between requests and jobs.
type Asked struct {
	Tab     string   `json:"tab,omitempty"`
	Search  string   `json:"search,omitempty"`
	Filters []string `json:"filters,omitempty"`
	Where   string   `json:"where,omitempty"`
	// Narrowed and Shape are what Screen.Narrowing and Screen.Shape made of
	// that for the person who asked.
	Narrowed []string `json:"narrowed"`
	Shape    string   `json:"shape"`
	// Until is the highest key that matched, and Made the latest created_at,
	// kept when a key's order doesn't say which record is newer.
	Until string `json:"until"`
	Made  string `json:"made,omitempty"`
	// Thrown is the latest deleted_at of what was asked for in the trash: what
	// is thrown away after that stays.
	Thrown string `json:"thrown,omitempty"`
}

// Queueable says whether the queue can run the named action over many records.
func (s *Screen) Queueable(name string) bool {
	switch name {
	case "delete":
		return !s.NoBulkDelete
	case "restore":
		return s.Trash
	case "force-delete":
		return s.Trash && !s.NoBulkDelete
	}
	a, ok := s.Action(name)

	return ok && !a.Single && !a.Page && !a.NoQueue
}

// Ask checks a run over all that match before it is queued, and returns what to
// keep of it: which records, and what the form asked as JSON.
func (s *Screen) Ask(r *web.Request, name string, m Matching) (Asked, []byte, error) {
	if !s.Queueable(name) {
		return Asked{}, nil, &db.NotFoundError{Table: s.Model.Table}
	}
	input, err := s.keptInput(r, name)
	if err != nil {
		return Asked{}, nil, err
	}

	trashed := name == "restore" || name == "force-delete"
	query, err := s.confirmed(r, m, trashed, MostQueued)
	if err != nil {
		return Asked{}, nil, err
	}
	if err := s.recount(r, m.Tab, query, m.Count, MostQueued); err != nil {
		return Asked{}, nil, err
	}

	asked := Asked{Tab: m.Tab, Search: m.Search, Filters: m.Filters, Where: m.Where}
	if asked.Narrowed, err = s.Narrowing(r, m.Request); err != nil {
		return Asked{}, nil, err
	}
	if asked.Shape, err = s.Shape(r, m.Request); err != nil {
		return Asked{}, nil, err
	}
	if asked.Until, err = s.highest(r, m.Tab, query, s.Model.Key); err != nil {
		return Asked{}, nil, err
	}
	if made, ok := s.madeColumn(); ok {
		if asked.Made, err = s.highest(r, m.Tab, query, made); err != nil {
			return Asked{}, nil, err
		}
	}
	if trashed {
		if column, ok := s.Model.Column("deleted_at"); ok {
			if asked.Thrown, err = s.highest(r, m.Tab, query, column); err != nil {
				return Asked{}, nil, err
			}
		}
	}

	kept, err := json.Marshal(asked)
	if err != nil {
		return Asked{}, nil, fmt.Errorf("wheelhouse: keeping what to run on: %w", err)
	}
	if len(kept) > longestKept || len(input) > longestKept {
		return Asked{}, nil, &Refused{Message: lang.Get(r, "What you entered is too long to run in the background. Shorten it, or select fewer records.")}
	}

	return asked, input, nil
}

// keptInput is the form's values as JSON, checked to read back as they were.
func (s *Screen) keptInput(r *web.Request, name string) ([]byte, error) {
	// Delete and the others have no form, and Action of nothing answers as one.
	a, _ := s.Action(name)
	values, err := a.inputs(r, s)
	if err != nil {
		return nil, err
	}
	input, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: keeping what the form asked: %w", err)
	}
	// A type may write itself as text that it doesn't read back.
	kept, err := a.read(input)
	for field, value := range values {
		if err != nil || !reflect.DeepEqual(kept[field], value) {
			return nil, fmt.Errorf("wheelhouse: %s's action %q can't run in the background: its input %q reads differently once stored. Add NoQueue to the action", s.Slug, name, field)
		}
	}

	return input, nil
}

// read is the kept JSON as the values the action's function gets.
func (a Action) read(input []byte) (map[string]any, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return nil, err
	}
	values := map[string]any{}
	if a.Form == nil {
		return values, nil
	}
	for _, f := range a.Form.Fields {
		value := reflect.New(reflect.PointerTo(inputType(f)))
		if text, ok := raw[f.Name]; ok {
			if err := json.Unmarshal(text, value.Interface()); err != nil {
				return nil, fmt.Errorf("the input %q: %w", f.Name, err)
			}
		}
		values[f.Name] = value.Elem().Interface()
	}

	return values, nil
}

// madeColumn is the created_at that bounds a run whose keys aren't in the order
// the records were made. One that can be empty would leave records out.
func (s *Screen) madeColumn() (meta.Column, bool) {
	switch kind := meta.ValueType(s.Model.Key.Type).Kind(); {
	case kind >= reflect.Int && kind <= reflect.Uint64:
		return meta.Column{}, false
	}
	made, ok := s.Model.Column("created_at")

	return made, ok && !made.Nullable && meta.ValueType(made.Type) == reflect.TypeFor[time.Time]()
}

// highest is the largest value of the column among the matching records, as
// text.
func (s *Screen) highest(ctx context.Context, tab string, query records.Query, column meta.Column) (string, error) {
	query.Sort, query.Desc = column.Name, true
	keys, err := s.from(tab).Ordered(ctx, query, 1)
	switch {
	case err != nil:
		return "", searchDown(ctx, err)
	case len(keys) == 0:
		return "", reload(ctx)
	}
	found, ok := plain(reflect.ValueOf(keys[0]))
	if !ok {
		return "", reload(ctx)
	}
	key := format("", found)
	if column.Name == s.Model.Key.Name {
		return key, nil
	}
	record, err := s.from(tab).Find(ctx, query.Scope, key, false)
	if err != nil {
		return "", err
	}
	value, ok := plain(fieldOf(reflect.ValueOf(record).Elem(), column.Index))
	if at, is := value.Interface().(time.Time); ok && is {
		return at.UTC().Format(time.RFC3339Nano), nil
	}

	return "", reload(ctx)
}

// Batch is the next keys of the run, in key order, after the one given. A list
// that now makes another query than it did when asked is refused, as it would
// act on other records.
func (s *Screen) Batch(ctx context.Context, a Asked, after string, limit int) ([]string, error) {
	req := Request{Tab: a.Tab, Search: a.Search, Filters: a.Filters, Where: a.Where}
	query, shown, applied, named, err := s.matches(ctx, req)
	if err != nil {
		return nil, err
	}
	// Told from the very query the keys are read with.
	shape, err := s.shape(ctx, a.Tab, query)
	if err != nil {
		return nil, err
	}
	if shape != a.Shape || !slices.Equal(s.narrowing(req, shown, applied, named), a.Narrowed) {
		return nil, &Refused{Message: lang.Get(ctx, "This list can't be prepared in the background. Narrow it and try again.")}
	}
	bound := func(column meta.Column, text string) error {
		var to any
		if meta.ValueType(column.Type) == reflect.TypeFor[time.Time]() {
			at, err := time.Parse(time.RFC3339Nano, text)
			if err != nil {
				return fmt.Errorf("wheelhouse: reading where the run ends: %w", err)
			}
			to = at
		} else {
			key, ok := parseKey(s.Model, column, text)
			if !ok {
				return fmt.Errorf("wheelhouse: reading where the run ends: %q isn't a key", text)
			}
			to = widened(reflect.ValueOf(key))
		}
		query.Matches = append(slices.Clone(query.Matches), records.Match{Column: column.Name, To: to})

		return nil
	}
	if err := bound(s.Model.Key, a.Until); err != nil {
		return nil, err
	}
	if made, ok := s.madeColumn(); ok && a.Made != "" {
		if err := bound(made, a.Made); err != nil {
			return nil, err
		}
	}
	if column, ok := s.Model.Column("deleted_at"); ok && a.Thrown != "" {
		if err := bound(column, a.Thrown); err != nil {
			return nil, err
		}
	}
	var from any
	if after != "" {
		key, ok := parseKey(s.Model, s.Model.Key, after)
		if !ok {
			return nil, fmt.Errorf("wheelhouse: reading where the run is: %q isn't a key", after)
		}
		from = key
	}
	page, err := s.from(a.Tab).Keys(ctx, query, from, limit)
	if err != nil {
		return nil, searchDown(ctx, err)
	}
	keys := make([]string, len(page))
	for i, record := range page {
		keys[i] = keyOf(reflect.ValueOf(record).Elem(), s.Model.Key)
	}

	return keys, nil
}

// One does the named action to one record of a run, in its own transaction,
// which last ends: its error takes the record back. The title is set for a
// record the user may view.
func (s *Screen) One(ctx context.Context, name string, input []byte, key string, last func(context.Context) error) (string, error) {
	switch name {
	case "delete":
		return s.delete(ctx, key, last)
	case "restore":
		return s.restore(ctx, key, last)
	case "force-delete":
		return s.forceDelete(ctx, key, last)
	}
	a, ok := s.Action(name)
	if !ok || a.Page {
		return "", &db.NotFoundError{Table: s.Model.Table}
	}
	values, err := a.read(input)
	if err != nil {
		return "", fmt.Errorf("wheelhouse: reading what the form asked: %w", err)
	}
	title, _, err := s.act(ctx, a, key, values, last)

	return title, err
}
