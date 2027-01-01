package screens

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Record is one record, as its page and its form show it.
type Record struct {
	Key, Title string
	// Version is sent back with a save.
	Version              string
	Values               map[string]Value
	MayUpdate, MayDelete bool
	// Actions are the names of those the user may run on the record now.
	Actions []string
	// Cells are what the resource's Detail shows, and nil without one.
	Cells map[string]Cell
	// DeletedAt is when a record in the trash was moved there, and nil for a
	// live one.
	DeletedAt                  *string
	MayRestore, MayForceDelete bool
}

// Stale is a save of a record that was changed after it was read.
type Stale struct{ Current Record }

func (*Stale) Error() string { return "This record was changed after you opened it." }

// StatusCode is 409 Conflict.
func (*Stale) StatusCode() int { return http.StatusConflict }

// Refused is a write refused as a whole, not for one field.
type Refused struct{ Message string }

func (r *Refused) Error() string { return r.Message }

// StatusCode is 422 Unprocessable Content.
func (*Refused) StatusCode() int { return http.StatusUnprocessableEntity }

// Option is a record a picker offers.
type Option struct{ Value, Label string }

const (
	optionsPerSearch = 20
	// How often a write is tried again after a deadlock.
	writeAttempts = 3
)

// PostgreSQL's and MySQL's codes for text that doesn't fit its column.
var unstorable = []string{"22001", "22021", "1406"}

var versionText = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Record reads a record the user may view.
func (s *Screen) Record(ctx context.Context, key string) (Record, error) {
	record, err := s.Source.Find(ctx, s.Visible(ctx), key, false)
	if err != nil {
		return Record{}, err
	}
	if err := s.MayView(ctx, record); err != nil {
		return Record{}, err
	}

	return s.describe(ctx, record, false)
}

// describe reads a record for its page. One in the trash can only be restored
// or deleted for good.
func (s *Screen) describe(ctx context.Context, record any, trashed bool) (Record, error) {
	value := reflect.ValueOf(record).Elem()
	out := Record{Key: keyOf(value, s.Model.Key), Version: s.Version(value), Values: s.Values(value)}
	if out.Title = Text(value, s.Model.Title()); out.Title == "" {
		out.Title = out.Key
	}

	if s.Form != nil {
		for _, f := range s.Form.Fields {
			if f.Relation == nil || out.Values[f.Name].Value == nil {
				continue
			}
			input, err := f.linked(ctx, value, out.Values[f.Name])
			if err != nil {
				return Record{}, err
			}
			out.Values[f.Name] = input
		}
	}

	if s.Detail != nil {
		related, err := s.related(ctx, s.Detail.Columns, []any{record})
		if err != nil {
			return Record{}, err
		}
		// The page is where a record is read, so no text is cut.
		out.Cells = s.cells(ctx, s.Detail.Columns, value, related, 0)
	}

	var err error
	if trashed {
		at, _ := s.Model.DeletedAt()
		if since, ok := plain(fieldOf(value, at.Index)); ok {
			written := format(spec.DateTime, since)
			out.DeletedAt = &written
		}
		if out.MayRestore, err = allowed(s.MayRestore(ctx, record)); err != nil {
			return Record{}, err
		}
		out.MayForceDelete, err = allowed(s.MayForceDelete(ctx, record))

		return out, err
	}
	if s.Trash {
		// Asked now, so that undoing a delete is offered only when it works.
		if out.MayRestore, err = allowed(s.MayRestore(ctx, s.asDeleted(ctx, record))); err != nil {
			return Record{}, err
		}
	}
	if out.MayUpdate, err = allowed(s.MayUpdate(ctx, record)); err != nil {
		return Record{}, err
	}
	if out.MayDelete, err = allowed(s.MayDelete(ctx, record)); err != nil {
		return Record{}, err
	}
	out.Actions, err = s.OfferedActions(ctx, record)

	return out, err
}

func allowed(err error) (bool, error) {
	var denial *auth.Denial
	if errors.As(err, &denial) {
		return false, nil
	}

	return err == nil, err
}

// linked names the record a relationship points at, or says it is hidden.
func (f Field) linked(ctx context.Context, record reflect.Value, input Value) (Value, error) {
	key, ok := plain(fieldOf(record, f.Column.Index))
	if !ok {
		return input, nil
	}
	title := f.Related.Model.Title()
	// The record it has is named even from the trash.
	found, err := f.readable(ctx, f.Related.Source.WithTrash(), []string{title.Name}, key.Interface())
	switch {
	case err != nil:
		return input, err
	case len(found) == 0:
		input.Hidden = true
	default:
		if input.Label = Text(reflect.ValueOf(found[0]).Elem(), title); input.Label == "" {
			input.Label = *input.Value
		}
	}

	return input, nil
}

// pickable reads the related record with the key, if it may be chosen.
func (f Field) pickable(ctx context.Context, columns []string, key any) ([]any, error) {
	return f.readable(ctx, f.Related.Source, columns, key)
}

// readable reads it from source, if the user may see it.
func (f Field) readable(ctx context.Context, source records.Source, columns []string, key any) ([]any, error) {
	if seen, err := allowed(f.Related.MayViewAny(ctx)); !seen {
		return nil, err
	}

	return source.ByKeys(ctx, f.Related.Visible(ctx), f.Relation.OwnerKey, columns, []any{key})
}

// Create makes a record from the request's inputs and returns its key. via,
// when set, names the parent whose relationship the record is made under.
func (s *Screen) Create(r *web.Request, via string) (string, error) {
	var fixed db.Values
	if via == "" {
		if err := s.MayCreate(r); err != nil {
			return "", err
		}
	} else {
		parent, err := s.reach(r, via, false)
		if err != nil {
			return "", err
		}
		if err := s.mayCreateUnder(r, parent.table); err != nil {
			return "", err
		}
		fixed = parent.filled()
	}
	values, err := s.Checked(r, nil, fixed)
	if err != nil {
		return "", err
	}

	var key string
	err = db.TransactionWithAttempts(r, writeAttempts, func(ctx context.Context) error {
		if via != "" {
			if err := s.claim(ctx, via, values); err != nil {
				return err
			}
		}
		record := s.Source.New()
		zeros, err := s.fill(record, values)
		if err != nil {
			return err
		}
		if err := s.Source.Create(ctx, record, zeros); err != nil {
			return err
		}
		key = keyOf(reflect.ValueOf(record).Elem(), s.Model.Key)

		_, err = s.stays(ctx, key)

		return err
	})
	if err != nil {
		return "", refusal(r, err, false, func() error {
			_, err := s.Checked(r, nil, fixed)

			return err
		})
	}

	return key, nil
}

// Update saves the request's inputs, unless the record was changed since the
// version they were made from. via, when set, keeps the save to a record of
// that parent's.
func (s *Screen) Update(r *web.Request, key, via string) (Record, error) {
	record, err := s.Source.Find(r, s.Visible(r), key, false)
	if err != nil {
		return Record{}, err
	}
	if err := s.mayEdit(r, record); err != nil {
		return Record{}, err
	}
	var fixed db.Values
	if via != "" {
		parent, err := s.under(r, via, record)
		if err != nil {
			return Record{}, err
		}
		fixed = parent.filled()
	}
	// Before the rules, so that a changed record is said to be one rather than
	// have its new values refused. A live check carries no version.
	version, err := sentVersion(r)
	if !r.IsPrecognitive() {
		if err != nil {
			return Record{}, err
		}
		if err := s.unchanged(r, record, version); err != nil {
			return Record{}, err
		}
	}
	values, err := s.Checked(r, record, fixed)
	if err != nil {
		return Record{}, err
	}

	err = db.TransactionWithAttempts(r, writeAttempts, func(ctx context.Context) error {
		// The transaction's first read, so that MySQL sees the latest row.
		locked, err := s.Source.Find(ctx, s.Visible(ctx), key, true)
		if err != nil {
			return err
		}
		if err := s.mayEdit(ctx, locked); err != nil {
			return err
		}
		if err := s.unchanged(ctx, locked, version); err != nil {
			return err
		}
		if via != "" {
			if _, err := s.under(ctx, via, locked); err != nil {
				return err
			}
		}
		if err := s.Source.Update(ctx, locked, values); err != nil {
			return err
		}
		saved, err := s.stays(ctx, key)
		if err != nil {
			return err
		}
		// Else the answer would refuse a save that was made.
		seen, err := allowed(s.MayView(ctx, saved))
		if err == nil && !seen {
			err = leaving(ctx)
		}

		return err
	})
	if err != nil {
		return Record{}, refusal(r, err, false, func() error {
			_, err := s.Checked(r, record, fixed)

			return err
		})
	}

	return s.Record(r, key)
}

func (s *Screen) mayEdit(ctx context.Context, record any) error {
	if err := s.MayView(ctx, record); err != nil {
		return err
	}

	return s.MayUpdate(ctx, record)
}

// Delete removes a record the user may delete.
func (s *Screen) Delete(ctx context.Context, key string) error {
	_, err := s.delete(ctx, key, nil)

	return err
}

// delete is Delete, naming the record for a report when the user may view it.
// last ends its transaction.
func (s *Screen) delete(ctx context.Context, key string, last func(context.Context) error) (title string, err error) {
	err = db.TransactionWithAttempts(ctx, writeAttempts, func(ctx context.Context) error {
		record, err := s.Source.Find(ctx, s.Visible(ctx), key, true)
		if err != nil {
			return err
		}
		view, err := allowed(s.MayView(ctx, record))
		if err != nil {
			return err
		}
		if view {
			title = s.titleOf(record)
		}
		if err := s.MayDelete(ctx, record); err != nil {
			return err
		}

		if err := s.remove(ctx, record); err != nil {
			return err
		}

		return after(ctx, last)
	})
	if err != nil {
		return title, refusal(ctx, err, true, nil)
	}

	return title, nil
}

// unchanged is nil while the record is still at the version.
func (s *Screen) unchanged(ctx context.Context, record any, version string) error {
	if version == s.Version(reflect.ValueOf(record).Elem()) {
		return nil
	}
	current, err := s.describe(ctx, record, false)
	if err != nil {
		return err
	}

	return &Stale{Current: current}
}

// A record saved where the user can't see it is not saved.
func (s *Screen) stays(ctx context.Context, key string) (any, error) {
	record, err := s.Source.Find(ctx, s.Visible(ctx), key, false)
	if db.IsNotFound(err) {
		return nil, leaving(ctx)
	}

	return record, err
}

func leaving(ctx context.Context) error {
	return auth.Deny(lang.Get(ctx, "You can't save this: the record would leave what you may see."))
}

func sentVersion(r *web.Request) (string, error) {
	input, err := r.JSON[map[string]any]()
	if err != nil {
		return "", err
	}
	version, _ := input["_version"].(string)
	if !versionText.MatchString(version) {
		return "", &Refused{Message: lang.Get(r, "Reload the page and try again.")}
	}

	return version, nil
}

// refusal says what the database refused in the panel's words, never its own.
// check runs the rules again, for a value taken since they passed.
func refusal(ctx context.Context, err error, deleting bool, check func() error) error {
	message := ""
	switch db.FailureOf(err) {
	case db.UniqueViolation:
		if check != nil {
			if failed := check(); failed != nil {
				return failed
			}
		}
		message = "Another record already has one of these values."
	case db.ForeignKeyViolation:
		message = "Something this record points at no longer exists."
		if deleting {
			message = "Other records use this one, so it can't be deleted."
		}
	case db.CheckViolation, db.InvalidValue:
		message = "The database can't store one of these values."
	default:
		var query *db.QueryError
		if !errors.As(err, &query) || !slices.Contains(unstorable, query.Code) {
			return err
		}
		message = "The database can't store one of these values."
	}

	return &Refused{Message: lang.Get(ctx, message)}
}

// fill sets a new record's fields. It returns the zero values, which the
// database's defaults would otherwise replace.
func (s *Screen) fill(record any, values db.Values) (db.Values, error) {
	into := reflect.ValueOf(record).Elem()
	zeros := db.Values{}
	for name, value := range values {
		column, ok := s.Model.Column(name)
		if !ok || value == nil {
			continue
		}
		if err := set(fieldAt(into, column), reflect.ValueOf(value)); err != nil {
			return nil, fmt.Errorf("wheelhouse: setting %s.%s: %w", s.Model.Type, column.Field, err)
		}
		if column.HasDefault && reflect.ValueOf(value).IsZero() {
			zeros[name] = value
		}
	}

	return zeros, nil
}

// The column's field, making the embedded structs on the way to it.
func fieldAt(record reflect.Value, column meta.Column) reflect.Value {
	v := record
	for i, n := range column.Index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(n)
	}

	return v
}

func set(target, value reflect.Value) error {
	if target.Kind() == reflect.Pointer {
		target.Set(reflect.New(target.Type().Elem()))
		target = target.Elem()
	}
	t := target.Type()
	switch {
	case value.Type().AssignableTo(t):
		target.Set(value)
	case t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null"):
		target.FieldByName("Valid").SetBool(true)

		return set(target.Field(0), value)
	// Go converts a number to text as the character with that code.
	case value.Type().ConvertibleTo(t) && (t.Kind() != reflect.String || value.Kind() == reflect.String):
		target.Set(value.Convert(t))
	default:
		scanner, ok := target.Addr().Interface().(sql.Scanner)
		if !ok {
			return fmt.Errorf("a %s can't hold a %s", t, value.Type())
		}

		return scanner.Scan(value.Interface())
	}

	return nil
}

// keyed offers the one record whose key was typed, for a model with no text to
// search.
func (s *Screen) keyed(ctx context.Context, key string) ([]Option, bool, error) {
	record, err := s.Source.Find(ctx, s.Visible(ctx), key, false)
	if db.IsNotFound(err) {
		return []Option{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	value := reflect.ValueOf(record).Elem()
	option := Option{Value: keyOf(value, s.Model.Key), Label: Text(value, s.Model.Title())}
	if option.Label == "" {
		option.Label = option.Value
	}

	return []Option{option}, false, nil
}

// Options are the records a relationship's picker offers, and whether there
// are more.
func (s *Screen) Options(ctx context.Context, name, search string) ([]Option, bool, error) {
	return picks(ctx, s.Form, name, search)
}

// ActionOptions is Options for a field of an action's form.
func (s *Screen) ActionOptions(ctx context.Context, a Action, name, search string) ([]Option, bool, error) {
	return picks(ctx, a.Form, name, search)
}

func picks(ctx context.Context, form *Form, name, search string) ([]Option, bool, error) {
	at := -1
	if form != nil {
		at = slices.IndexFunc(form.Fields, func(f Field) bool { return f.Name == name && f.Relation != nil })
	}
	if at < 0 {
		return nil, false, web.Errorf(http.StatusNotFound, "Not Found")
	}
	f := form.Fields[at]

	return offer(ctx, f.Related, f.Relation, search)
}

// offer is a page of a resource's records for a picker, by their title.
func offer(ctx context.Context, related *Screen, relation *meta.Relation, search string) ([]Option, bool, error) {
	if err := related.MayViewAny(ctx); err != nil {
		return nil, false, err
	}

	title := related.Model.Title()
	owner, ok := related.Model.Column(relation.OwnerKey)
	if !ok {
		return nil, false, fmt.Errorf("wheelhouse: %s has no column %q", related.Model.Type, relation.OwnerKey)
	}
	query := records.Query{
		Scope:   related.Visible(ctx),
		Columns: []string{owner.Name, title.Name},
		Search:  CleanSearch(search),
		Sort:    title.Name,
		Key:     related.Model.Key.Name,
		Page:    pagination.Page{Number: 1, Size: optionsPerSearch},
		Total:   records.None,
	}
	if title.Family == meta.Text && !uuidColumn(related.Model, title) {
		query.SearchIn = []string{title.Name}
	} else if query.Search != "" && owner.Name == related.Model.Key.Name {
		return related.keyed(ctx, query.Search)
	}
	page, err := related.Source.List(ctx, query)
	if err != nil {
		return nil, false, err
	}

	options := make([]Option, len(page.Records))
	for i, record := range page.Records {
		value := reflect.ValueOf(record).Elem()
		option := Option{Value: keyOf(value, owner), Label: Text(value, title)}
		if option.Label == "" {
			option.Label = option.Value
		}
		options[i] = option
	}

	return options, page.More, nil
}
