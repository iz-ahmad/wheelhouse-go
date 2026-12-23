// Package meta reads what a panel needs to know about a model from its struct,
// by the framework's own rules: its table, columns and relationships.
//
// Everything that mirrors a rule of the framework lives here, and contract
// tests fail if the framework changes one.
package meta

import (
	"database/sql/driver"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Model is what a model's struct says about its rows. Callers share it and must
// not change it.
type Model struct {
	Type      reflect.Type
	Table     string
	Key       Column
	Columns   []Column
	Relations []Relation
}

// Column is a column of a model's table and the field that holds it.
type Column struct {
	// Name is the column's name, and Field the Go field's, such as
	// "Price.Amount" for an embedded struct.
	Name, Field string
	// Index is the field's path, for reflect.Value.FieldByIndex.
	Index []int
	Type  reflect.Type
	// Nullable reports whether the field can hold NULL.
	Nullable bool
	// HasDefault reports whether the field is tagged db:",default".
	HasDefault bool
}

// Column returns the column named name.
func (m *Model) Column(name string) (Column, bool) {
	i := slices.IndexFunc(m.Columns, func(c Column) bool { return c.Name == name })
	if i < 0 {
		return Column{}, false
	}

	return m.Columns[i], true
}

// Relation returns the relationship named name, which is its field's name in
// snake case.
func (m *Model) Relation(name string) (Relation, bool) {
	i := slices.IndexFunc(m.Relations, func(r Relation) bool { return r.Name == name })
	if i < 0 {
		return Relation{}, false
	}

	return m.Relations[i], true
}

// models remembers what was read, by type. What a type says never changes, so
// applications can share it.
var models sync.Map

// Of reads the model type t, a struct such as Post.
func Of(t reflect.Type) (*Model, error) {
	if t == nil || t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("meta: a model is a struct with an ID field, but %v isn't a struct: use the model's struct type, such as Post", t)
	}
	if m, ok := models.Load(t); ok {
		return m.(*Model), nil
	}

	m, err := read(t)
	if err != nil {
		return nil, err
	}
	stored, _ := models.LoadOrStore(t, m)

	return stored.(*Model), nil
}

func read(t reflect.Type) (m *Model, err error) {
	// The framework panics on a struct it can't map.
	defer func() {
		if p := recover(); p != nil {
			m, err = nil, fmt.Errorf("meta: %s can't be read as a model: %v", t, p)
		}
	}()

	key, err := model.KeyField(t)
	if err != nil {
		return nil, fmt.Errorf("meta: %w", err)
	}

	m = &Model{Type: t, Table: db.TableName(t.Name())}
	if named, ok := reflect.New(t).Interface().(interface{ TableName() string }); ok {
		m.Table = named.TableName()
	}

	for _, f := range db.Fields(t) {
		field := t.FieldByIndex(f.Index)
		_, options, _ := strings.Cut(field.Tag.Get("db"), ",")
		column := Column{
			Name:       f.Column,
			Field:      fieldPath(t, f.Index),
			Index:      slices.Clone(f.Index),
			Type:       field.Type,
			Nullable:   nullable(field.Type),
			HasDefault: slices.Contains(strings.Split(options, ","), "default"),
		}
		m.Columns = append(m.Columns, column)
		if slices.Equal(f.Index, key.Index) {
			m.Key = column
		}
	}

	m.Relations, err = relationsOf(t, m.Key.Name)
	if err != nil {
		return nil, err
	}

	return m, nil
}

// fieldPath names the field at index, leaving out the anonymous structs it is
// promoted through.
func fieldPath(t reflect.Type, index []int) string {
	var names []string
	for i := range index {
		field := t.FieldByIndex(index[:i+1])
		if !field.Anonymous {
			names = append(names, field.Name)
		}
	}

	return strings.Join(names, ".")
}

// nullable reports whether a field of type t can hold NULL: a pointer, or one
// of database/sql's Null types.
func nullable(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		return true
	}

	return t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null") && t.Implements(reflect.TypeFor[driver.Valuer]())
}
