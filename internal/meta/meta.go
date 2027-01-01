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
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// IntendedKey is the session key auth.RedirectIntended reads, which the
// framework keeps to itself.
const IntendedKey = "url.intended"

// NotSearchable reports a model that laravel.Options.Searchable doesn't list.
// The framework has no error value for it.
func NotSearchable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "isn't searchable")
}

// Model is shared between callers; don't change it.
type Model struct {
	Type      reflect.Type
	Table     string
	Key       Column
	Columns   []Column
	Relations []Relation

	generatesKey, fillsItself bool
}

type Column struct {
	Name, Field string
	Index       []int
	Type        reflect.Type
	Nullable    bool
	HasDefault  bool
	Family      Family
	// Hidden is a field the application keeps out of its own JSON.
	Hidden bool
	// Secret columns are never shown, sent or selected.
	Secret bool
}

func (m *Model) Column(name string) (Column, bool) {
	i := slices.IndexFunc(m.Columns, func(c Column) bool { return c.Name == name })
	if i < 0 {
		return Column{}, false
	}

	return m.Columns[i], true
}

// DeletedAt is the column that says a record is in the trash: a time that can
// be empty, called deleted_at.
func (m *Model) DeletedAt() (Column, bool) {
	c, ok := m.Column("deleted_at")
	if !ok || !c.Nullable || ValueType(c.Type) != reflect.TypeFor[time.Time]() {
		return Column{}, false
	}

	return c, true
}

func (m *Model) Relation(name string) (Relation, bool) {
	i := slices.IndexFunc(m.Relations, func(r Relation) bool { return r.Name == name })
	if i < 0 {
		return Relation{}, false
	}

	return m.Relations[i], true
}

// Safe to share between applications: a type never changes.
var models sync.Map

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

// Row describes the columns of the struct a join row is read into, which has
// no key and no relationships.
func Row(t reflect.Type) (m *Model, err error) {
	// The framework panics on a struct it can't map.
	defer func() {
		if p := recover(); p != nil {
			m, err = nil, fmt.Errorf("meta: %s can't be read as a join row: %v", t, p)
		}
	}()

	return &Model{Type: t, Columns: columnsOf(t)}, nil
}

func columnsOf(t reflect.Type) []Column {
	var columns []Column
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
			Family:     FamilyOf(field.Type),
			Hidden:     hidden(t, f.Index),
		}
		column.Secret = secret(field.Type, column.Family, append(fieldNames(t, f.Index), column.Name)...)
		columns = append(columns, column)
	}

	return columns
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

	m.Columns = columnsOf(t)
	if i := slices.IndexFunc(m.Columns, func(c Column) bool { return slices.Equal(c.Index, key.Index) }); i >= 0 {
		m.Key = m.Columns[i]
	}

	m.generatesKey = generatesKey(key)
	_, m.fillsItself = reflect.New(t).Interface().(model.CreatingHook)

	m.Relations, err = relationsOf(t, m.Key.Name)
	if err != nil {
		return nil, err
	}

	return m, nil
}

// GeneratesKey says a new record gets its key from the framework or the
// database, and not from the application.
func (m *Model) GeneratesKey() bool { return m.generatesKey }

// FillsItself says the model has a Creating hook, which may set what a form
// doesn't.
func (m *Model) FillsItself() bool { return m.fillsItself }

// NeedsValue says a new record has to bring a value for c.
func (m *Model) NeedsValue(c Column) bool {
	switch {
	case c.Nullable || c.HasDefault || c.Name == m.Key.Name && m.generatesKey:
		return false
	default:
		return c.Name != "created_at" && c.Name != "updated_at" && c.Name != "deleted_at"
	}
}

// The framework's rules for new primary keys.
func generatesKey(key reflect.StructField) bool {
	_, options, _ := strings.Cut(key.Tag.Get("db"), ",")
	for option := range strings.SplitSeq(options, ",") {
		if option == "uuid" || option == "ulid" || option == "default" {
			return true
		}
	}
	t := key.Type

	return t.PkgPath() == "uuid" && t.Name() == "UUID" || t.Kind() >= reflect.Int && t.Kind() <= reflect.Uint64
}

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

func nullable(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		return true
	}

	return t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null") && t.Implements(reflect.TypeFor[driver.Valuer]())
}
