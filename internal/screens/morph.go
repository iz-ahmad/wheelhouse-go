package screens

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Target is a model that a morph_to relationship may point at: the name its
// type column holds, and the resource whose rules apply.
type Target struct {
	Name string
	Of   *Screen
}

// targets are the resources whose models implement the relationship's
// interface, by the first resource of each model.
func targets(iface reflect.Type, built []*Screen) []Target {
	var out []Target
	for _, s := range built {
		t := s.Model.Type
		if reflect.PointerTo(t).Implements(iface) && screenOf(t, built) == s {
			out = append(out, Target{Name: meta.MorphName(t), Of: s})
		}
	}

	return out
}

// morphs are the model's morph_to relationships with both their columns.
func morphs(model *meta.Model) []meta.Relation {
	var out []meta.Relation
	for _, r := range model.Relations {
		if r.Kind != meta.MorphTo {
			continue
		}
		_, typed := model.Column(r.Name + "_type")
		if _, keyed := model.Column(r.Name + "_id"); typed && keyed {
			out = append(out, r)
		}
	}

	return out
}

// morphOf is the relationship that the column is one of the two of.
func morphOf(model *meta.Model, column string) (meta.Relation, bool) {
	for _, r := range morphs(model) {
		if column == r.Name+"_type" || column == r.Name+"_id" {
			return r, true
		}
	}

	return meta.Relation{}, false
}

// morphColumns are the type and key columns of a morph_to relationship.
func (b builder) morphColumns(from string, r meta.Relation) (typed, keyed meta.Column, ok bool) {
	for _, half := range []struct {
		name string
		into *meta.Column
	}{{r.Name + "_type", &typed}, {r.Name + "_id", &keyed}} {
		column, found := b.model.Column(half.name)
		if !found {
			b.add(fmt.Sprintf("%s: the relationship %q reads %s.%s, which isn't a column.", from, r.Name, b.model.Type, half.name), "Add the field.")

			return typed, keyed, false
		}
		if column.Secret {
			b.secret(from, half.name)

			return typed, keyed, false
		}
		*half.into = column
	}
	if typed.Family != meta.Text && typed.Family != meta.Enum {
		b.add(fmt.Sprintf("%s: %s holds the name of a model, so it must be a string.", from, typed.Field), "")

		return typed, keyed, false
	}

	return typed, keyed, true
}

// morphTargets are the targets a screen needs at least one of, with no name
// that stands for two models.
func (b builder) morphTargets(from, call string, r meta.Relation, built []*Screen) ([]Target, bool) {
	found := targets(r.Related, built)
	if len(found) == 0 {
		b.add(fmt.Sprintf("%s: %s needs a resource for a model that implements %s, whose policy decides what can be picked.", from, call, r.Related),
			"Add one to Config.Resources.")

		return nil, false
	}
	for i, target := range found {
		if at := slices.IndexFunc(found[:i], func(other Target) bool { return other.Name == target.Name }); at >= 0 {
			b.add(fmt.Sprintf("%s: %s and %s both have the morph name %q.", from, found[at].Of.Model.Type, target.Of.Model.Type, target.Name),
				"Give one a MorphName method.")

			return nil, false
		}
	}

	return found, true
}

// tieMorph finds the morph_to relationship a field changes.
func (b builder) tieMorph(tied *Field, built []*Screen) bool {
	source := call(tied.Field)
	r, ok := b.model.Relation(tied.Name)
	switch {
	case !ok:
		var names []string
		for _, r := range b.model.Relations {
			if r.Kind == meta.MorphTo {
				names = append(names, r.Name)
			}
		}
		b.unknown("Form", tied.Name, b.model.Type, "relationship", names)

		return false
	case r.Kind != meta.MorphTo:
		b.add(fmt.Sprintf("Form: %s is a %s relationship, and needs a morph_to one.", source, r.Kind), "")

		return false
	}
	typed, keyed, ok := b.morphColumns("Form", r)
	if !ok {
		return false
	}
	found, ok := b.morphTargets("Form", source, r, built)
	if !ok {
		return false
	}
	tied.Column, tied.TypeColumn, tied.Targets = keyed, &typed, found

	return true
}

// tieMorphColumn is a column that names a morph_to relationship's record.
func (b builder) tieMorphColumn(source string, s spec.Column, r meta.Relation) (Column, bool) {
	call := fmt.Sprintf("column.%s(%q)", constructor(s.Kind), s.Name)
	typed, keyed, ok := b.morphColumns(source, r)
	if !ok {
		return Column{}, false
	}
	if s.Kind != spec.Text {
		b.add(fmt.Sprintf("%s: %s names a record, which only column.Text can.", source, call), "Use column.Text.")
	}
	if s.Sortable {
		b.add(fmt.Sprintf("%s: %s can't be sorted by a related column yet.", source, call), "Remove Sortable.")
	}
	if s.Searchable {
		b.add(fmt.Sprintf("%s: %s can't be searched by a related column yet.", source, call), "Remove Searchable.")
	}
	tied := Column{Column: s, Field: keyed, TypeColumn: &typed, Relation: &r}
	tied.Column = labelled(tied.Column, tied)

	return tied, true
}

// target splits "<slug>:<key>", and reports false for a slug the relationship
// can't point at.
func (f Field) target(text string) (Target, string, bool) {
	slug, key, ok := strings.Cut(text, ":")
	at := slices.IndexFunc(f.Targets, func(t Target) bool { return t.Of.Slug == slug })
	if !ok || at < 0 {
		return Target{}, "", false
	}

	return f.Targets[at], key, true
}

// morphValue is "<slug>:<key>" of what a record points at. A name that no
// resource has is kept behind a "?", which no slug holds.
func (f Field) morphValue(record reflect.Value) Value {
	name, key := Text(record, *f.TypeColumn), canonical(plain(fieldOf(record, f.Column.Index)))
	if name == "" || key == nil {
		return Value{}
	}
	slug := "?" + name
	if at := slices.IndexFunc(f.Targets, func(t Target) bool { return t.Name == name }); at >= 0 {
		slug = f.Targets[at].Of.Slug
	}
	text := slug + ":" + *key

	return Value{Value: &text}
}

// morphLinked names the record a morph_to field points at, or says it is
// hidden. The record it has is named even from the trash.
func (f Field) morphLinked(ctx context.Context, input Value) (Value, error) {
	target, text, ok := f.target(*input.Value)
	if !ok {
		input.Hidden = true

		return input, nil
	}
	found, err := target.find(ctx, target.Of.Source.WithTrash(), text)
	switch {
	case err != nil:
		return input, err
	case found == nil:
		input.Hidden = true
	default:
		if input.Label = Text(reflect.ValueOf(found).Elem(), target.Of.Model.Title()); input.Label == "" {
			input.Label = text
		}
	}

	return input, nil
}

// find is the target's record with the key, if the user may see it in source.
func (t Target) find(ctx context.Context, source records.Source, text string) (any, error) {
	if seen, err := allowed(t.Of.MayViewAny(ctx)); !seen {
		return nil, err
	}
	model := t.Of.Model
	key, ok := parseKey(model, model.Key, text)
	if !ok {
		return nil, nil
	}
	found, err := source.ByKeys(ctx, t.Of.Visible(ctx), model.Key.Name, []string{model.Title().Name}, []any{key})
	if err != nil || len(found) == 0 {
		return nil, err
	}

	return found[0], nil
}

// Types are the resources whose records the user may pick in a morph_to field.
func (f Field) Types(ctx context.Context) ([]*Screen, error) {
	var out []*Screen
	for _, target := range f.Targets {
		seen, err := allowed(target.Of.MayViewAny(ctx))
		if err != nil {
			return nil, err
		}
		if seen {
			out = append(out, target.Of)
		}
	}

	return out, nil
}

// MorphOptions are the records of one type that a morph_to field offers, and
// whether there are more.
func (s *Screen) MorphOptions(ctx context.Context, name, of, search string) ([]Option, bool, error) {
	none := web.Errorf(http.StatusNotFound, "Not Found")
	if s.Form == nil {
		return nil, false, none
	}
	at := slices.IndexFunc(s.Form.Fields, func(f Field) bool { return f.Name == name && f.Targets != nil })
	if at < 0 {
		return nil, false, none
	}
	targets := s.Form.Fields[at].Targets
	to := slices.IndexFunc(targets, func(t Target) bool { return t.Of.Slug == of })
	if to < 0 {
		return nil, false, none
	}
	related := targets[to].Of

	return offer(ctx, related, &meta.Relation{OwnerKey: related.Model.Key.Name}, search, nil)
}

// morphable takes a record the user may see of a type the relationship can
// point at, or the one the record already has.
type morphable struct {
	model   *meta.Model
	field   Field
	current *string
}

func (m morphable) Validate(ctx context.Context, f validation.Field) error {
	if m.current != nil && *m.current == f.String() {
		return nil
	}
	target, text, ok := m.field.target(f.String())
	if ok {
		// The key has to fit this model's column too.
		_, ok = parseKey(m.model, m.field.Column, text)
	}
	if ok {
		found, err := target.find(ctx, target.Of.Source, text)
		if err != nil {
			return err
		}
		ok = found != nil
	}
	if ok {
		return nil
	}

	return &validation.Failure{Rule: "exists"}
}

// pointed is a target's record with the column that names it.
type pointed struct {
	record reflect.Value
	title  meta.Column
}

// morphed reads what each record of a page points at, one query a type, keyed
// by the record's key.
func (s *Screen) morphed(ctx context.Context, c Column, page []any) (map[string]pointed, error) {
	found := map[string]pointed{}
	for _, target := range c.Morph {
		model := target.Of.Model
		var keys []any
		// The records that hold each key of this type.
		holders := map[string][]string{}
		for _, record := range page {
			value := reflect.ValueOf(record).Elem()
			if Text(value, *c.TypeColumn) != target.Name {
				continue
			}
			key, ok := parseKey(model, model.Key, Text(value, c.Field))
			if !ok {
				continue
			}
			text := Text(value, c.Field)
			if holders[text] == nil {
				keys = append(keys, key)
			}
			holders[text] = append(holders[text], keyOf(value, s.Model.Key))
		}
		if len(keys) == 0 {
			continue
		}
		seen, err := allowed(target.Of.MayViewAny(ctx))
		if err != nil {
			return nil, err
		}
		if !seen {
			continue
		}
		title := model.Title()
		// A name that went blank would look like lost data, so one in the
		// trash is still named.
		read, err := target.Of.Source.WithTrash().ByKeys(ctx, target.Of.Visible(ctx), model.Key.Name, []string{title.Name}, keys)
		if err != nil {
			return nil, err
		}
		for _, record := range read {
			value := reflect.ValueOf(record).Elem()
			for _, holder := range holders[keyOf(value, model.Key)] {
				found[holder] = pointed{record: value, title: title}
			}
		}
	}

	return found, nil
}
