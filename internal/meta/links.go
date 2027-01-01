package meta

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
)

// Link is how a relationship reaches its records from a parent, by the
// framework's rules. Columns are named without their tables.
type Link struct {
	Kind Kind
	// Related is the model reached, and Element what the field holds: the
	// same, or a type that adds a join row to it.
	Related, Element reflect.Type
	// Local is the parent's column whose value picks the records.
	Local string
	// Remote holds that value: a column of the related table, of the join
	// table, or of the intermediate one.
	Remote string
	// Holds is the type of the Remote column, or nil for a join table that
	// doesn't describe it.
	Holds reflect.Type
	// Morph narrows the table that holds Remote to the parent's type.
	Morph *Morph
	// Join is the join table between the parent and the related records.
	Join *Join
	// Through is the second leg of a through relationship.
	Through *Through
	// Scope is the method of Element that the relationship's tag names.
	Scope  string
	OfMany bool
}

// Morph is a polymorphic type column and the name it holds.
type Morph struct{ Column, Value string }

// Join is a join table.
type Join struct {
	Table string
	// Column holds the related record's key.
	Column string
	// Row is the struct of the join row's own columns, when the model says.
	Row reflect.Type
}

// Through leads from the intermediate table to the related one.
type Through struct {
	Table string
	// Local is the intermediate column that Remote, a related one, holds.
	Local, Remote string
	// Trash says intermediate records can be in the trash.
	Trash bool
	// Morph narrows the related table to the intermediate model's type.
	Morph *Morph
	// Scope is the method of Element that the second leg's tag names.
	Scope   string
	Element reflect.Type
}

// MorphName is what a polymorphic type column holds for t.
func MorphName(t reflect.Type) string {
	if named, ok := reflect.New(t).Interface().(interface{ MorphName() string }); ok {
		return named.MorphName()
	}

	return db.ColumnName(t.Name())
}

var legs = []Kind{HasOne, HasMany, MorphOne, MorphMany}

// LinkOf reads how the relationship called name reaches its records. A
// belongs_to or morph_to relationship keeps its key on the parent, so it has
// no link.
func LinkOf(parent *Model, name string) (Link, error) {
	r, ok := parent.Relation(name)
	if !ok {
		names := make([]string, len(parent.Relations))
		for i, r := range parent.Relations {
			names[i] = r.Name
		}

		return Link{}, fmt.Errorf("meta: %s has no relationship %q: it has %s", parent.Type, name, cmp.Or(strings.Join(names, ", "), "none"))
	}
	if r.Kind == BelongsTo || r.Kind == MorphTo {
		return Link{}, fmt.Errorf("meta: %s.%s is a %s relationship, whose key is on %[1]s itself: show it as a field or a column", parent.Type, r.Field, r.Kind)
	}
	if r.Kind == HasOneThrough || r.Kind == HasManyThrough {
		return throughLink(parent, r)
	}

	link := Link{
		Kind:    r.Kind,
		Related: r.Related,
		Element: parent.Type.FieldByIndex(r.Index).Type.Elem(),
		Local:   cmp.Or(r.Options["local_key"], parent.Key.Name),
		Scope:   r.Options["scope"],
		OfMany:  r.Options["of_many"] != "",
	}
	morph := r.Options["name"]
	own := db.ColumnName(parent.Type.Name()) + "_id"
	other := db.ColumnName(r.Related.Name()) + "_id"
	switch r.Kind {
	case HasOne, HasMany:
		link.Remote = r.ForeignKey
	case MorphOne, MorphMany:
		link.Remote = morph + "_id"
		link.Morph = &Morph{morph + "_type", MorphName(parent.Type)}
	case BelongsToMany:
		names := []string{db.ColumnName(parent.Type.Name()), db.ColumnName(r.Related.Name())}
		slices.Sort(names)
		link.Remote = cmp.Or(r.Options["parent_column"], own)
		link.Join = &Join{Table: cmp.Or(r.Options["table"], strings.Join(names, "_")), Column: cmp.Or(r.Options["related_column"], other)}
	case MorphToMany:
		link.Remote = morph + "_id"
		link.Morph = &Morph{morph + "_type", MorphName(parent.Type)}
		link.Join = &Join{Table: cmp.Or(r.Options["table"], db.TableName(morph)), Column: cmp.Or(r.Options["related_column"], other)}
	case MorphedByMany:
		link.Remote = cmp.Or(r.Options["parent_column"], own)
		link.Morph = &Morph{morph + "_type", MorphName(r.Related)}
		link.Join = &Join{Table: cmp.Or(r.Options["table"], db.TableName(morph)), Column: morph + "_id"}
	}
	holder, describe := r.Related, Of
	if link.Join != nil {
		link.Join.Row = joinRow(link.Element)
		holder, describe = link.Join.Row, Row
	}
	if holder != nil {
		described, err := describe(holder)
		if err == nil {
			column, _ := described.Column(link.Remote)
			link.Holds = column.Type
		}
	}

	return link, nil
}

// A through relationship is two legs: parent to intermediate, and
// intermediate to related.
func throughLink(parent *Model, r Relation) (Link, error) {
	wrong := func(format string, args ...any) (Link, error) {
		return Link{}, fmt.Errorf("meta: %s.%s: %w", parent.Type, r.Field, fmt.Errorf(format, args...))
	}
	near, far, _ := strings.Cut(r.Options["through"], ".")
	first, ok := parent.Relation(near)
	if !ok || !slices.Contains(legs, first.Kind) {
		return wrong("through=%s names no has_one, has_many, morph_one or morph_many relationship of %s", r.Options["through"], parent.Type)
	}
	if first.Options["scope"] != "" {
		return wrong("its first leg, %s, has a scope, which the panel can't apply through another model yet", first.Name)
	}
	intermediate, err := Of(first.Related)
	if err != nil {
		return wrong("%w", err)
	}
	second, ok := intermediate.Relation(far)
	if !ok || !slices.Contains(legs, second.Kind) {
		return wrong("through=%s names no has_one, has_many, morph_one or morph_many relationship of %s", r.Options["through"], intermediate.Type)
	}
	from, err := LinkOf(parent, near)
	if err != nil {
		return wrong("%w", err)
	}
	to, err := LinkOf(intermediate, far)
	if err != nil {
		return wrong("%w", err)
	}
	_, trash := intermediate.DeletedAt()

	return Link{
		Kind:    r.Kind,
		Related: r.Related,
		Element: parent.Type.FieldByIndex(r.Index).Type.Elem(),
		Local:   from.Local,
		Remote:  from.Remote,
		Holds:   from.Holds,
		Morph:   from.Morph,
		Through: &Through{
			Table: intermediate.Table, Local: to.Local, Remote: to.Remote,
			Trash: trash, Morph: to.Morph, Scope: to.Scope, Element: to.Element,
		},
		Scope:  r.Options["scope"],
		OfMany: r.Options["of_many"] != "",
	}, nil
}

// Held is a parent's value as the Remote column takes it: a number is written
// out for a column of text.
func (l Link) Held(value any) any {
	t := l.Holds
	if t == nil {
		return value
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.PkgPath() == "database/sql" && strings.HasPrefix(t.Name(), "Null") {
		t = t.Field(0).Type
	}
	if t.Kind() != reflect.String {
		return value
	}
	switch v := reflect.ValueOf(value); {
	case v.CanInt():
		return strconv.FormatInt(v.Int(), 10)
	case v.CanUint():
		return strconv.FormatUint(v.Uint(), 10)
	default:
		return value
	}
}

func joinRow(element reflect.Type) reflect.Type {
	for i := range element.NumField() {
		if field := element.Field(i); field.Tag.Get("model") == "join" {
			return field.Type
		}
	}

	return nil
}
