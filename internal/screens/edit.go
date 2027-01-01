package screens

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/conditions"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// FieldEdit is one field's new value. Values and Was hold exactly the field's
// inputs, its own and its currency's: what to save, and what the person saw.
type FieldEdit struct {
	Field  string
	Values map[string]*string
	Was    map[string]*string
}

// Moved is an edit of a value that was changed since it was seen. Values are
// what its inputs have now.
type Moved struct{ Values map[string]Value }

func (*Moved) Error() string { return "This value was changed since you saw it." }

// StatusCode is 409 Conflict.
func (*Moved) StatusCode() int { return http.StatusConflict }

// How often an edit starts over when the record changes while it is saved.
const editAttempts = 3

// Edit changes one field of a record, as a save of its form would, with the
// other inputs as the record has them.
func (s *Screen) Edit(r *web.Request, key string, edit FieldEdit) (Record, error) {
	for attempt := 1; ; attempt++ {
		saved, err := s.edit(r, key, edit)
		var stale *Stale
		if !errors.As(err, &stale) {
			return saved, err
		}
		if attempt == editAttempts {
			moved := &Moved{Values: map[string]Value{}}
			for name := range edit.Values {
				moved.Values[name] = stale.Current.Values[name]
			}

			return Record{}, moved
		}
	}
}

func (s *Screen) edit(r *web.Request, key string, edit FieldEdit) (Record, error) {
	record, err := s.Source.Find(r, s.Visible(r), key, false)
	if err != nil {
		return Record{}, err
	}
	if err := s.mayEdit(r, record); err != nil {
		return Record{}, err
	}

	f, ok := s.editableField(edit.Field)
	if !ok {
		return Record{}, web.Errorf(http.StatusNotFound, "Not Found")
	}
	inputs := []string{f.Name}
	if name := f.CurrencyInput(); name != "" {
		inputs = append(inputs, name)
	}
	if !exactly(edit.Values, inputs) || !exactly(edit.Was, inputs) {
		return Record{}, &Refused{Message: lang.Get(r, "Reload the page and try again.")}
	}

	value := reflect.ValueOf(record).Elem()
	sub := submission{current: s.Values(value)}
	read := map[string]*string{}
	for _, f := range s.Form.Fields {
		read[f.Name] = sub.current[f.Name].Value
	}
	if shown, conditional := conditions.Visible(s.Form.conditions(), read)[f.Name]; conditional && !shown {
		return Record{}, &Refused{Message: lang.Get(r, "This field isn't used for this record.")}
	}
	holds := func(values map[string]*string) bool {
		return !slices.ContainsFunc(inputs, func(name string) bool {
			var text *string
			if given := values[name]; given != nil {
				text = sent(*given)
			}

			return !same(sub, name, text)
		})
	}
	if !holds(edit.Was) {
		if !holds(edit.Values) {
			return Record{}, s.moved(r, record, inputs)
		}

		// It was saved before, and the answer was lost.
		return s.describe(r, record, false)
	}

	held, err := s.held(r, record)
	if err != nil {
		return Record{}, err
	}
	body := map[string]any{"_version": s.version(record, held)}
	for name, current := range sub.current {
		body[name] = current.Value
	}
	for name, given := range edit.Values {
		body[name] = given
	}
	whole, err := withBody(r, body)
	if err != nil {
		return Record{}, err
	}

	return s.Update(whole, key, "")
}

func (s *Screen) editableField(name string) (Field, bool) {
	if s.Form == nil {
		return Field{}, false
	}
	at := slices.IndexFunc(s.Form.Fields, func(f Field) bool { return f.Name == name })
	if at < 0 || !editable(s.Form.Fields[at], false) || s.Form.Fields[at].Links != nil {
		return Field{}, false
	}

	return s.Form.Fields[at], true
}

func exactly(values map[string]*string, inputs []string) bool {
	if len(values) != len(inputs) {
		return false
	}
	for _, name := range inputs {
		if _, ok := values[name]; !ok {
			return false
		}
	}

	return true
}

func (s *Screen) moved(r *web.Request, record any, inputs []string) error {
	current, err := s.describe(r, record, false)
	if err != nil {
		return err
	}
	moved := &Moved{Values: map[string]Value{}}
	for _, name := range inputs {
		moved.Values[name] = current.Values[name]
	}

	return moved
}

// withBody is the request with another JSON body. The router has read the one
// it came with, which validation would otherwise check.
func withBody(r *web.Request, body map[string]any) (*web.Request, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("wheelhouse: writing the fields of an edit: %w", err)
	}
	copied := r.Clone(r.Context())
	copied.Header.Set("Content-Type", "application/json")
	copied.Body = io.NopCloser(bytes.NewReader(raw))
	copied.ContentLength = int64(len(raw))

	return web.NewRequest(copied).WithContext(r.Context()), nil
}

var listEdits = []spec.FieldKind{
	spec.ToggleField, spec.SelectField, spec.TextField, spec.EmailField, spec.NumberField, spec.DecimalField,
}

var kindNames = map[spec.FieldKind]string{
	spec.TextareaField: "a textarea", spec.MoneyField: "money", spec.DateField: "a date",
	spec.DateTimeField: "a date and time", spec.BelongsField: "a relationship", spec.BelongsToManyField: "a relationship",
	spec.MorphField: "a relationship",
}

var fieldFor = map[spec.Kind]spec.FieldKind{
	spec.Text: spec.TextField, spec.Number: spec.NumberField, spec.Decimal: spec.DecimalField,
	spec.Money: spec.MoneyField, spec.Badge: spec.SelectField, spec.Boolean: spec.ToggleField,
	spec.Date: spec.DateField, spec.DateTime: spec.DateTimeField,
}

// edits ties each editable column to the field that changes its value. A list
// edits fewer kinds of field than a page does.
func (b builder) edits(s *Screen, source string, columns []Column, inList bool) {
	for i, c := range columns {
		if !c.Editable {
			continue
		}
		says := fmt.Sprintf("%s: column.%s(%q) is Editable, but ", source, constructor(c.Kind), c.Name)
		refuse := func(why, fix string) { b.add(says+why, fix) }

		// A related column is changed by picking another record.
		stored, wanted := c.Field.Name, fmt.Sprintf("field.%s(%q)", fieldConstructors[fieldFor[c.Kind]], c.Name)
		if c.Reach != nil || c.TypeColumn != nil {
			refuse("only a belongs_to relationship can be changed.", "Remove Editable.")

			continue
		}
		if c.Relation != nil {
			if inList {
				refuse("a list can't edit a relationship.", "Remove Editable.")

				continue
			}
			stored, wanted = c.Relation.ForeignKey, fmt.Sprintf("field.BelongsTo(%q)", c.Relation.Name)
		}
		var field *Field
		if s.Form != nil {
			if at := slices.IndexFunc(s.Form.Fields, func(f Field) bool { return f.Column.Name == stored }); at >= 0 {
				field = &s.Form.Fields[at]
			}
		}
		switch {
		case field == nil:
			refuse("the form has no field for it.", fmt.Sprintf("Add %s to Form, or remove Editable.", wanted))
		case field.ReadOnly:
			refuse("its field is ReadOnly.", "Remove Editable.")
		case field.OnlyOnCreate:
			refuse("its field is OnlyOnCreate.", "Remove Editable.")
		case inList && !slices.Contains(listEdits, field.Kind):
			refuse("a list can't edit "+kindNames[field.Kind]+".", "Remove Editable.")
		case s.Policy != nil && !s.Policy.Has("update"):
			refuse("the policy has no Update, so nobody could.", "Add Update to the policy, or remove Editable.")
		default:
			columns[i].Edits = field.Name
		}
	}
}
