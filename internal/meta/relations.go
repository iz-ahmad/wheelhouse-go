package meta

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Kind is a kind of relationship, as a model tag names it.
type Kind string

// The relationships the framework has.
const (
	BelongsTo      Kind = "belongs_to"
	HasOne         Kind = "has_one"
	HasMany        Kind = "has_many"
	BelongsToMany  Kind = "belongs_to_many"
	MorphTo        Kind = "morph_to"
	MorphOne       Kind = "morph_one"
	MorphMany      Kind = "morph_many"
	MorphToMany    Kind = "morph_to_many"
	MorphedByMany  Kind = "morphed_by_many"
	HasOneThrough  Kind = "has_one_through"
	HasManyThrough Kind = "has_many_through"
)

var (
	toOne  = []Kind{BelongsTo, HasOne, MorphOne, HasOneThrough}
	toMany = []Kind{HasMany, BelongsToMany, MorphMany, MorphToMany, MorphedByMany, HasManyThrough}
)

// Relation is a relationship field of a model.
type Relation struct {
	// Name is what With takes, and Field the Go field's name.
	Name, Field string
	Kind        Kind
	// Related is the related model's type, or for morph_to the interface its
	// models implement.
	Related reflect.Type
	Index   []int
	// The key columns of a belongs_to (ForeignKey here, OwnerKey there) and of
	// a has_one or has_many (LocalKey here, ForeignKey there). The other kinds
	// keep only Options.
	ForeignKey, OwnerKey, LocalKey string
	// Options are the model tag's options.
	Options map[string]string
}

// relationsOf reads the fields of t that have a model tag. key is t's key
// column.
func relationsOf(t reflect.Type, key string) ([]Relation, error) {
	var relations []Relation
	for i := range t.NumField() {
		field := t.Field(i)
		tag, ok := field.Tag.Lookup("model")
		if !ok {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if isAggregate(name) {
			continue
		}

		r := Relation{
			Name:    db.ColumnName(field.Name),
			Field:   field.Name,
			Kind:    Kind(name),
			Index:   field.Index,
			Options: map[string]string{},
		}
		for option := range strings.SplitSeq(options, ",") {
			if k, v, ok := strings.Cut(option, "="); ok {
				r.Options[k] = v
			}
		}

		related, err := relatedType(t, field, r.Kind)
		if err != nil {
			return nil, err
		}
		r.Related = related

		switch r.Kind {
		case BelongsTo:
			owner, err := keyColumn(related)
			if err != nil {
				return nil, fmt.Errorf("meta: %s.%s: %w", t, field.Name, err)
			}
			r.ForeignKey = cmp.Or(r.Options["foreign_key"], r.Name+"_id")
			r.OwnerKey = cmp.Or(r.Options["owner_key"], owner)
		case HasOne, HasMany:
			r.ForeignKey = cmp.Or(r.Options["foreign_key"], db.ColumnName(t.Name())+"_id")
			r.LocalKey = cmp.Or(r.Options["local_key"], key)
		}

		relations = append(relations, r)
	}

	return relations, nil
}

// isAggregate reports whether a tag marks a field that holds a count, sum or
// other aggregate of a relationship, which is neither a column nor a
// relationship.
func isAggregate(tag string) bool {
	if tag == "count" {
		return true
	}
	fn, _, ok := strings.Cut(tag, "=")

	return ok && slices.Contains([]string{"sum", "avg", "min", "max", "exists"}, fn)
}

// relatedType returns the model that the field of a relationship holds.
func relatedType(t reflect.Type, field reflect.StructField, kind Kind) (reflect.Type, error) {
	wrong := func(want string) error {
		return fmt.Errorf("meta: %s.%s is a %s relationship, so make it %s, not %s", t, field.Name, kind, want, field.Type)
	}

	var related reflect.Type
	switch {
	case kind == MorphTo:
		if field.Type.Kind() != reflect.Interface {
			return nil, wrong("an interface that its models implement")
		}

		return field.Type, nil
	case slices.Contains(toOne, kind):
		if field.Type.Kind() != reflect.Pointer || field.Type.Elem().Kind() != reflect.Struct {
			return nil, wrong("a pointer to a model")
		}
		related = field.Type.Elem()
	case slices.Contains(toMany, kind):
		if field.Type.Kind() != reflect.Slice || field.Type.Elem().Kind() != reflect.Struct {
			return nil, wrong("a slice of models")
		}
		related = field.Type.Elem()
	default:
		return nil, fmt.Errorf("meta: %s.%s is tagged model:%q, which isn't a relationship: use %s, %s or %s",
			t, field.Name, kind, MorphTo, join(toOne), join(toMany))
	}

	return joinedModel(related), nil
}

func join(kinds []Kind) string {
	names := make([]string, len(kinds))
	for i, k := range kinds {
		names[i] = string(k)
	}

	return strings.Join(names, ", ")
}

// joinedModel returns the model that a join row's struct embeds, or t itself.
func joinedModel(t reflect.Type) reflect.Type {
	var embedded reflect.Type
	holdsJoinRow := false
	for i := range t.NumField() {
		switch field := t.Field(i); {
		case field.Tag.Get("model") == "join":
			holdsJoinRow = true
		case field.Anonymous && field.Type.Kind() == reflect.Struct && field.IsExported():
			embedded = field.Type
		}
	}
	if holdsJoinRow && embedded != nil {
		return embedded
	}

	return t
}

// keyColumn returns the column of t's key.
func keyColumn(t reflect.Type) (string, error) {
	key, err := model.KeyField(t)
	if err != nil {
		return "", err
	}
	for _, f := range db.Fields(t) {
		if slices.Equal(f.Index, key.Index) {
			return f.Column, nil
		}
	}

	return "", fmt.Errorf("%s has no column for its ID field", t)
}
