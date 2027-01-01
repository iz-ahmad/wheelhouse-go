package screens

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// manyToMany says a relationship links records through a join table.
func manyToMany(kind meta.Kind) bool {
	return kind == meta.BelongsToMany || kind == meta.MorphToMany || kind == meta.MorphedByMany
}

// needed are the join row's own columns that a new link would have to bring.
func needed(link meta.Link) ([]string, error) {
	own := joinColumns(link)
	if len(own) == 0 {
		return nil, nil
	}
	row, err := meta.Row(link.Join.Row)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(own, func(name string) bool {
		c, ok := row.Column(name)

		return ok && !row.NeedsValue(c)
	}), nil
}

// tieLinks finds the many-to-many relationship a picker changes.
func (b builder) tieLinks(tied *Field, built []*Screen) bool {
	source := call(tied.Field)
	r, ok := b.model.Relation(tied.Name)
	switch {
	case !ok:
		var names []string
		for _, r := range b.model.Relations {
			if manyToMany(r.Kind) {
				names = append(names, r.Name)
			}
		}
		b.unknown("Form", tied.Name, b.model.Type, "relationship", names)

		return false
	case !manyToMany(r.Kind):
		b.add(fmt.Sprintf("Form: %s is a %s relationship, and needs a many-to-many one.", source, r.Kind), "")

		return false
	}
	link, err := meta.LinkOf(b.model, r.Name)
	if err != nil {
		b.add(fmt.Sprintf("Form: %s.", reason(err)), "Fix the model's struct.")

		return false
	}
	if link.Scope != "" {
		b.add(fmt.Sprintf("Form: %s has scope= on its relationship, which a picker can't keep to.", source),
			"Show it as a table in Relations instead.")

		return false
	}
	columns, err := needed(link)
	if err != nil {
		b.add(fmt.Sprintf("Form: %s.", reason(err)), "Fix the join row's struct.")

		return false
	}
	if len(columns) > 0 {
		b.add(fmt.Sprintf("Form: %s can't fill %s of the join row.", source, strings.Join(columns, ", ")),
			"Show it as a table in Relations instead, or give the column a default.")

		return false
	}
	related, err := meta.Of(link.Related)
	if err != nil {
		b.add(fmt.Sprintf("Form: %s.", reason(err)), "Fix the model's struct.")

		return false
	}
	of, ok := b.resourceOf("Form", source, related, built)
	if !ok {
		return false
	}
	r.OwnerKey = related.Key.Name
	tied.Relation, tied.Related, tied.Links = &r, of, &link

	return true
}

// picked is what a many-to-many field of a record holds, among the records the
// user may see. over says there are more than a picker takes.
type picked struct {
	options []Option
	keys    []any
	over    bool
}

func (p picked) values() []string {
	out := make([]string, len(p.options))
	for i, o := range p.options {
		out[i] = o.Value
	}

	return out
}

// linksOf reads what a record's picker holds.
func (s *Screen) linksOf(ctx context.Context, record any, f Field) (picked, error) {
	if seen, err := allowed(f.Related.MayViewAny(ctx)); !seen {
		return picked{}, err
	}
	column, ok := s.Model.Column(f.Links.Local)
	if !ok {
		return picked{}, fmt.Errorf("wheelhouse: %s has no column %q", s.Model.Type, f.Links.Local)
	}
	value, ok := plain(fieldOf(reflect.ValueOf(record).Elem(), column.Index))
	if !ok {
		return picked{}, nil
	}
	related := f.Related.Model
	title := related.Title()
	page, err := f.Related.Source.List(ctx, records.Query{
		Scope:   f.Related.Visible(ctx),
		Via:     &records.Via{Link: *f.Links, Value: f.Links.Held(value.Interface())},
		Columns: []string{title.Name},
		Sort:    related.Key.Name,
		Key:     related.Key.Name,
		Page:    pagination.Page{Number: 1, Size: MostSelected},
		Total:   records.None,
	})
	if err != nil {
		return picked{}, err
	}
	out := picked{over: page.More}
	for _, found := range page.Records {
		value := reflect.ValueOf(found).Elem()
		option := Option{Value: keyOf(value, related.Key), Label: Text(value, title)}
		if option.Label == "" {
			option.Label = option.Value
		}
		out.options = append(out.options, option)
		out.keys = append(out.keys, fieldOf(value, related.Key.Index).Interface())
	}

	return out, nil
}

// held is what each picker of the form holds for a record, by its name.
func (s *Screen) held(ctx context.Context, record any) (map[string]picked, error) {
	out := map[string]picked{}
	if s.Form == nil {
		return out, nil
	}
	for _, f := range s.Form.Fields {
		if f.Links == nil {
			continue
		}
		links, err := s.linksOf(ctx, record, f)
		if err != nil {
			return nil, err
		}
		out[f.Name] = links
	}

	return out, nil
}

// version is Version with what the pickers hold, which no column says.
func (s *Screen) version(record any, held map[string]picked) string {
	version := s.Version(reflect.ValueOf(record).Elem())
	if len(held) == 0 {
		return version
	}
	hash := sha256.New()
	hash.Write([]byte(version))
	for _, f := range s.Form.Fields {
		if links, ok := held[f.Name]; ok {
			hash.Write(fmt.Appendf(nil, "%s:%t:%q;", f.Name, links.over, links.values()))
		}
	}

	return hex.EncodeToString(hash.Sum(nil))
}

// chosen are the keys a picker is sent, each once. It reports false for a text
// that can't be a key.
func (f Field) chosen(texts []string) ([]any, bool) {
	var keys []any
	seen := map[string]bool{}
	for _, text := range texts {
		key, ok := parseKey(f.Related.Model, f.Related.Model.Key, text)
		if !ok {
			return nil, false
		}
		if !seen[fmt.Sprint(key)] {
			seen[fmt.Sprint(key)] = true
			keys = append(keys, key)
		}
	}

	return keys, true
}

// offered reports whether the user may see every record of the keys.
func (f Field) offered(ctx context.Context, keys []any) (bool, error) {
	if len(keys) == 0 {
		return true, nil
	}
	if seen, err := allowed(f.Related.MayViewAny(ctx)); !seen {
		return false, err
	}
	found, err := f.Related.among(ctx, keys)

	return len(found) == len(keys), err
}

// linkable takes a picker's keys when each is a record the user may see.
type linkable struct{ field Field }

func (l linkable) Validate(ctx context.Context, f validation.Field) error {
	texts, _ := f.Value.([]string)
	keys, ok := l.field.chosen(texts)
	if ok {
		var err error
		if ok, err = l.field.offered(ctx, keys); err != nil {
			return err
		}
	}
	if ok {
		return nil
	}

	return &validation.Failure{Rule: "exists"}
}

// kept says a request leaves a picker as the record has it: the same keys in
// any order.
func kept(given any, links picked) bool {
	items, ok := given.([]any)
	if !ok || len(items) != len(links.options) {
		return false
	}
	sent := map[string]bool{}
	for _, item := range items {
		if text, ok := item.(string); ok {
			sent[text] = true
		}
	}

	// Each held key among as many items means none is sent twice.
	return !slices.ContainsFunc(links.values(), func(key string) bool { return !sent[key] })
}

// sync makes the records each picker links what was sent. Only those the user
// may see are detached.
func (s *Screen) sync(ctx context.Context, record any, sent map[string][]any) error {
	for _, f := range s.Form.Fields {
		keys, ok := sent[f.Name]
		if !ok {
			continue
		}
		offered, err := f.offered(ctx, keys)
		if err != nil {
			return err
		}
		if !offered {
			return &Refused{Message: lang.Get(ctx, "Some of these records can't be linked. Reload the page and try again.")}
		}
		links, err := s.linksOf(ctx, record, f)
		if err != nil {
			return err
		}
		add := map[any]db.Values{}
		wanted := map[string]bool{}
		for _, key := range keys {
			wanted[fmt.Sprint(key)] = true
			add[key] = db.Values{}
		}
		var remove []any
		for _, key := range links.keys {
			if !wanted[fmt.Sprint(key)] {
				remove = append(remove, key)

				continue
			}
			for sent := range add {
				if fmt.Sprint(sent) == fmt.Sprint(key) {
					delete(add, sent)
				}
			}
		}
		if _, err := s.Source.Detach(ctx, record, f.Relation.Name, remove); err != nil {
			return err
		}
		if len(add) > 0 {
			if err := s.Source.Attach(ctx, record, f.Relation.Name, add); err != nil {
				return err
			}
		}
	}

	return nil
}
