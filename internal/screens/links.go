package screens

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// LinkRequest is what a request attaches, and what it gives the join rows.
type LinkRequest struct {
	Keys   []string       `json:"keys"`
	Values map[string]any `json:"values"`
}

var errNotFound = web.Errorf(http.StatusNotFound, "Not Found")

// linking reads a parent whose links the user may change through the table of
// the relationship.
func (s *Screen) linking(ctx context.Context, key, relation string, lock bool) (any, reached, error) {
	record, found, err := s.holder(ctx, relation, key, nil, lock)
	if err != nil {
		return nil, reached{}, err
	}
	if !found.table.Links {
		return nil, reached{}, errNotFound
	}
	if err := found.table.Of.MayViewAny(ctx); err != nil {
		return nil, reached{}, err
	}
	if err := s.MayUpdate(ctx, record); err != nil {
		return nil, reached{}, err
	}
	if found.via.Value == nil {
		return nil, reached{}, &Refused{Message: lang.Get(ctx, "This record has no value for its related records to hold.")}
	}

	return record, found, nil
}

// asked reads the keys a request names, each once, and says whether any of
// its texts can't be a key of this resource.
func (s *Screen) asked(ctx context.Context, texts []string) (keys []any, unread bool, err error) {
	switch {
	case len(texts) == 0:
		return nil, false, reload(ctx)
	case len(texts) > MostSelected:
		return nil, false, &Refused{Message: lang.Get(ctx, "Select at most 100 records at a time.")}
	}
	seen := map[string]bool{}
	for _, text := range texts {
		key, ok := parseKey(s.Model, s.Model.Key, text)
		if !ok {
			unread = true

			continue
		}
		if !seen[fmt.Sprint(key)] {
			seen[fmt.Sprint(key)] = true
			keys = append(keys, key)
		}
	}

	return keys, unread, nil
}

// among are the keys of records the user may see, as the records hold them.
func (s *Screen) among(ctx context.Context, keys []any) ([]any, error) {
	column := s.Model.Key.Name
	found, err := s.Source.ByKeys(ctx, s.Visible(ctx), column, []string{column}, keys)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(found))
	for i, record := range found {
		out[i] = fieldOf(reflect.ValueOf(record).Elem(), s.Model.Key.Index).Interface()
	}

	return out, nil
}

// listed counts those of the keys that the parent's table lists.
func (s *Screen) listed(ctx context.Context, via records.Via, keys []any) (int, error) {
	counted, err := s.Source.Matching(ctx, records.Query{
		Scope: s.Visible(ctx), Via: &via, Key: s.Model.Key.Name,
		Matches: []records.Match{{Column: s.Model.Key.Name, In: keys}},
	})

	return counted.N, err
}

// joinValues checks what a request gives a join row against its form. current
// is the row being changed, or nil for a new one, and what isn't given keeps
// its value.
func joinValues(r *web.Request, pivot *Screen, current any, given map[string]any) (db.Values, error) {
	if pivot == nil {
		return db.Values{}, nil
	}
	body := map[string]any{}
	if current != nil {
		for name, value := range pivot.Values(reflect.ValueOf(current).Elem()) {
			body[name] = value.Value
		}
	}
	maps.Copy(body, given)
	request, err := withBody(r, body)
	if err != nil {
		return nil, err
	}

	return pivot.Checked(request, current, nil)
}

// Attach links the records the request names to the parent with the key. Each
// has to be one the user may see, and one already linked stays linked once.
func (s *Screen) Attach(r *web.Request, key, relation string) error {
	_, found, err := s.linking(r, key, relation, false)
	if err != nil {
		return err
	}
	asked, err := r.JSON[LinkRequest]()
	if err != nil {
		return err
	}
	of := found.table.Of
	keys, unread, err := of.asked(r, asked.Keys)
	if err != nil {
		return err
	}
	unlinkable := func(ctx context.Context) error {
		return &Refused{Message: lang.Get(ctx, "Some of these records can't be linked. Reload the page and try again.")}
	}
	if unread {
		return unlinkable(r)
	}
	values, err := joinValues(r, found.table.Pivot, nil, asked.Values)
	if err != nil {
		return err
	}

	err = db.TransactionWithAttempts(r, writeAttempts, func(ctx context.Context) error {
		record, found, err := s.linking(ctx, key, relation, true)
		if err != nil {
			return err
		}
		seen, err := of.among(ctx, keys)
		if err != nil {
			return err
		}
		if len(seen) != len(keys) {
			return unlinkable(ctx)
		}
		held, err := s.Source.Held(ctx, found.via, seen)
		if err != nil {
			return err
		}
		// A scope may leave a join row out of the relationship, which a second
		// row would then repeat.
		scoped := found.table.Link.Scope != ""
		if scoped {
			listed, err := of.listed(ctx, found.via, seen)
			if err != nil {
				return err
			}
			if len(held) > listed {
				return &Refused{Message: lang.Get(ctx, "One of these is already linked in another way.")}
			}
		}
		// What is linked already keeps what its join row holds.
		links := make(map[any]db.Values, len(seen))
		for _, related := range seen {
			if name, ok := plain(reflect.ValueOf(related)); !ok || !held[format("", name)] {
				links[related] = maps.Clone(values)
			}
		}
		if err := s.Source.Attach(ctx, record, found.table.Name, links); err != nil {
			return err
		}
		if !scoped {
			return nil
		}
		listed, err := of.listed(ctx, found.via, seen)
		if err == nil && listed < len(seen) {
			err = &Refused{Message: lang.Get(ctx, "With these values it wouldn't be listed here.")}
		}

		return err
	})
	if err != nil {
		return refusal(r, err, false, nil)
	}
	s.relinked(r, of)

	return nil
}

// Both lists, and what either resource counts, may have changed.
func (s *Screen) relinked(ctx context.Context, of *Screen) {
	s.Source.Changed(ctx)
	of.Source.Changed(ctx)
}

// Detach removes the parent's links to the records with the keys. A record the
// user can't see stays linked.
func (s *Screen) Detach(ctx context.Context, key, relation string, texts []string) error {
	_, found, err := s.linking(ctx, key, relation, false)
	if err != nil {
		return err
	}
	of := found.table.Of
	keys, _, err := of.asked(ctx, texts)
	if err != nil || len(keys) == 0 {
		return err
	}

	err = db.TransactionWithAttempts(ctx, writeAttempts, func(ctx context.Context) error {
		record, found, err := s.linking(ctx, key, relation, true)
		if err != nil {
			return err
		}
		seen, err := of.among(ctx, keys)
		if err != nil {
			return err
		}
		_, err = s.Source.Detach(ctx, record, found.table.Name, seen)

		return err
	})
	if err != nil {
		return refusal(ctx, err, false, nil)
	}
	s.relinked(ctx, of)

	return nil
}

// joinRow reads the join row of a record the parent's table lists, as a
// pointer to its struct, with the related record's key.
func (s *Screen) joinRow(ctx context.Context, found reached, text string) (key, row any, err error) {
	of := found.table.Of
	key, ok := parseKey(of.Model, of.Model.Key, text)
	if !ok || found.table.Pivot == nil {
		return nil, nil, errNotFound
	}
	listed, err := of.listed(ctx, found.via, []any{key})
	if err != nil || listed == 0 {
		if err == nil {
			err = errNotFound
		}

		return nil, nil, err
	}
	rows, err := found.table.Of.Source.LinkRows(ctx, found.via, []any{key})
	if err != nil {
		return nil, nil, err
	}
	for _, value := range rows {
		return key, value.Addr().Interface(), nil
	}

	return nil, nil, errNotFound
}

// LinkValues is what the join row of the related record holds, as its form
// shows it, under the related record's title.
func (s *Screen) LinkValues(ctx context.Context, key, relation, related string) (Record, error) {
	_, found, err := s.linking(ctx, key, relation, false)
	if err != nil {
		return Record{}, err
	}
	_, row, err := s.joinRow(ctx, found, related)
	if err != nil {
		return Record{}, err
	}
	of := found.table.Of
	record, err := of.Source.Find(ctx, of.Visible(ctx), related, false)
	if err != nil {
		return Record{}, err
	}
	value := reflect.ValueOf(record).Elem()
	out := Record{Key: keyOf(value, of.Model.Key), Title: Text(value, of.Model.Title())}
	if out.Title == "" {
		out.Title = out.Key
	}
	out.Values = found.table.Pivot.Values(reflect.ValueOf(row).Elem())

	return out, nil
}

// EditLink changes the join row of the related record, by the request's
// values.
func (s *Screen) EditLink(r *web.Request, key, relation, related string) error {
	_, found, err := s.linking(r, key, relation, false)
	if err != nil {
		return err
	}
	_, row, err := s.joinRow(r, found, related)
	if err != nil {
		return err
	}
	asked, err := r.JSON[LinkRequest]()
	if err != nil {
		return err
	}
	values, err := joinValues(r, found.table.Pivot, row, asked.Values)
	if err != nil || len(values) == 0 {
		return err
	}

	err = db.TransactionWithAttempts(r, writeAttempts, func(ctx context.Context) error {
		record, found, err := s.linking(ctx, key, relation, true)
		if err != nil {
			return err
		}
		linked, _, err := s.joinRow(ctx, found, related)
		if err != nil {
			return err
		}

		return s.Source.UpdateLink(ctx, record, found.table.Name, linked, values)
	})
	if err != nil {
		return refusal(r, err, false, nil)
	}
	s.relinked(r, found.table.Of)

	return nil
}

// Attachable is a page of the records that can still be linked to the parent.
func (s *Screen) Attachable(ctx context.Context, key, relation, search string) ([]Option, bool, error) {
	_, found, err := s.linking(ctx, key, relation, false)
	if err != nil {
		return nil, false, err
	}
	of := found.table.Of
	options, more, err := offer(ctx, of, &meta.Relation{OwnerKey: of.Model.Key.Name}, search, &found.via)
	if err != nil || len(options) == 0 {
		return options, more, err
	}
	// A record found by its key alone didn't go through the list's condition.
	keys := make([]any, 0, len(options))
	for _, option := range options {
		if parsed, ok := parseKey(of.Model, of.Model.Key, option.Value); ok {
			keys = append(keys, parsed)
		}
	}
	linked, err := s.Source.Held(ctx, found.via, keys)
	if err != nil {
		return nil, false, err
	}

	return slices.DeleteFunc(options, func(o Option) bool {
		return linked[o.Value]
	}), more, nil
}

// joinCells adds the join row's columns to the rows of a parent's table.
func (s *Screen) joinCells(ctx context.Context, text string, via records.Via, page []any, rows []Row) error {
	parts := strings.SplitN(text, "/", 3)
	at := slices.IndexFunc(s.all, func(other *Screen) bool { return other.Slug == parts[0] })
	if at < 0 || len(parts) != 3 {
		return nil
	}
	parent := s.all[at]
	table, ok := parent.Table(parts[1])
	if !ok || table.Pivot == nil {
		return nil
	}
	keys := make([]any, len(page))
	for i, record := range page {
		keys[i] = fieldOf(reflect.ValueOf(record).Elem(), s.Model.Key.Index).Interface()
	}
	held, err := s.Source.LinkRows(ctx, via, keys)
	if err != nil {
		return err
	}
	for i := range rows {
		if row, ok := held[rows[i].Key]; ok && row.IsValid() {
			maps.Copy(rows[i].Cells, table.Pivot.cells(ctx, table.Pivot.Columns, row, related{}, longestText))
		}
	}

	return nil
}
