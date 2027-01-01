package screens

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// How many columns a derived table shows between the title and created_at.
const between = 5

var longText = []string{"body", "content", "description", "bio", "notes", "summary", "html", "markdown", "text", "excerpt"}

// The columns a model's table starts with.
func derived(model *meta.Model) []column.Column {
	title := model.Title()
	columns := []column.Column{of(model, title.Name, title)}

	var rest []column.Column
	for _, r := range model.Relations {
		if r.Kind != meta.BelongsTo || r.Hidden {
			continue
		}
		if related, err := meta.Of(r.Related); err == nil {
			// A title that is only a key names nothing.
			if t := related.Title(); t.Name != related.Key.Name {
				rest = append(rest, of(related, r.Name+"."+t.Name, t))
			}
		}
	}
	for _, r := range morphs(model) {
		if !r.Hidden {
			rest = append(rest, column.Text(r.Name))
		}
	}
	for _, c := range model.Columns {
		if c.Name == title.Name || c.Name == model.Key.Name || !listed(model, c) {
			continue
		}
		if prefix, money := moneyOf(model, c); money {
			if prefix != "" {
				rest = append(rest, column.Money(prefix))
			}
			continue
		}
		rest = append(rest, of(model, c.Name, c))
	}
	columns = append(columns, rest[:min(len(rest), between)]...)

	if c, ok := model.Column("created_at"); ok && shown(c) && title.Name != c.Name {
		columns = append(columns, of(model, c.Name, c).Since())
	}

	for i, c := range columns {
		name := c.Spec().Name
		if _, ok := model.Column(name); ok || !isMorph(model, name) && !strings.Contains(name, ".") {
			columns[i] = c.Sortable()
		}
		if i == 0 && title.Family == meta.Text && !uuidColumn(model, title) {
			columns[i] = columns[i].Searchable()
		}
	}

	return columns
}

func shown(c meta.Column) bool {
	return !c.Secret && !c.Hidden && c.Family != meta.Other
}

func listed(model *meta.Model, c meta.Column) bool {
	switch c.Name {
	case "created_at", "updated_at", "deleted_at":
		return false
	}

	return shown(c) && !slices.Contains(longText, c.Name) && !reference(model, c)
}

func reference(model *meta.Model, c meta.Column) bool {
	if _, ok := morphOf(model, c.Name); ok {
		return true
	}
	if slices.ContainsFunc(model.Relations, func(r meta.Relation) bool { return r.Kind == meta.BelongsTo && r.ForeignKey == c.Name }) {
		return true
	}

	return strings.HasSuffix(c.Name, "_id") && (c.Family == meta.Number || c.Family == meta.Enum || c.Family == meta.Other)
}

func isMorph(model *meta.Model, name string) bool {
	return slices.ContainsFunc(morphs(model), func(r meta.Relation) bool { return r.Name == name })
}

// moneyOf says whether c is half of a money struct, and names the pair on its
// amount.
func moneyOf(model *meta.Model, c meta.Column) (prefix string, money bool) {
	for _, half := range []string{"_amount", "_currency"} {
		name, ok := strings.CutSuffix(c.Name, half)
		if !ok {
			continue
		}
		amount, currency, ok := model.Money(name)
		if !ok || !shown(amount) || !shown(currency) {
			continue
		}
		if half == "_amount" {
			return name, true
		}

		return "", true
	}

	return "", false
}

// of is the column of a field, by its family.
func of(model *meta.Model, name string, c meta.Column) column.Column {
	switch c.Family {
	case meta.Enum:
		// A key of a string type names a record; it isn't a status.
		if c.Name == model.Key.Name {
			return column.Text(name)
		}

		return column.Badge(name)
	case meta.Number:
		return column.Number(name)
	case meta.Decimal:
		return column.Decimal(name)
	case meta.Boolean:
		return column.Boolean(name)
	case meta.Date:
		return column.Date(name)
	case meta.DateTime:
		return column.DateTime(name)
	default:
		return column.Text(name)
	}
}

// trim applies Except and Only to the derived table.
func (b builder) trim(columns []column.Column, except, only []string) []column.Column {
	if len(only) > 0 {
		var picked []column.Column
		for _, name := range only {
			if c, ok := b.pick(columns, name); ok {
				picked = append(picked, c)
			}
		}
		columns = picked
	}

	for _, name := range except {
		target := b.hides(name)
		matches := func(c column.Column) bool {
			shown := c.Spec().Name

			return shown == target || strings.HasPrefix(shown, target+".")
		}
		// A many-to-many is only in the form.
		listed := func(r meta.Relation) bool { return r.Name == target && manyToMany(r.Kind) }
		if _, ok := b.model.Column(target); !ok && !slices.Contains(b.names(), target) && !slices.ContainsFunc(b.model.Relations, listed) && !slices.ContainsFunc(columns, matches) {
			b.unknown("Except", name, b.model.Type, "column", b.names())
			continue
		}
		columns = slices.DeleteFunc(columns, matches)
	}

	return columns
}

// The column of a table that shows name: money and relationships are shown
// under one name, whichever of their columns is given.
func (b builder) hides(name string) string {
	for _, half := range []string{"_amount", "_currency"} {
		if prefix, ok := strings.CutSuffix(name, half); ok {
			if _, _, money := b.model.Money(prefix); money {
				return prefix
			}
		}
	}
	for _, r := range b.model.Relations {
		if r.Kind == meta.BelongsTo && r.ForeignKey == name {
			return r.Name
		}
	}

	return name
}

func (b builder) pick(columns []column.Column, name string) (column.Column, bool) {
	if at := slices.IndexFunc(columns, func(c column.Column) bool {
		shown := c.Spec().Name

		return shown == name || strings.HasPrefix(shown, name+".")
	}); at >= 0 {
		return columns[at], true
	}

	if relation, ok := b.model.Relation(name); ok && relation.Kind == meta.BelongsTo {
		if related, err := meta.Of(relation.Related); err == nil {
			t := related.Title()

			return of(related, name+"."+t.Name, t), true
		}
	}
	if relation, rest, dotted := strings.Cut(name, "."); dotted {
		if r, ok := b.model.Relation(relation); ok && r.Kind == meta.BelongsTo {
			if related, err := meta.Of(r.Related); err == nil {
				if c, ok := related.Column(rest); ok {
					return of(related, name, c), true
				}
			}
		}

		// Tying it says what is wrong.
		return column.Text(name), true
	}
	if _, _, ok := b.model.Money(name); ok {
		return column.Money(name).Sortable(), true
	}
	c, ok := b.model.Column(name)
	switch {
	case !ok:
		b.unknown("Only", name, b.model.Type, "column", b.names())
	case c.Secret:
		b.secret("Only", name)
	case orderable(c) || c.Name == b.model.Key.Name:
		return of(b.model, name, c).Sortable(), true
	default:
		return of(b.model, name, c), true
	}

	return column.Column{}, false
}

// What a resource may name: columns, money structs and belongs_to relations.
func (b builder) names() []string {
	var names []string
	for _, c := range b.model.Columns {
		if c.Secret {
			continue
		}
		names = append(names, c.Name)
		if prefix, money := moneyOf(b.model, c); money && prefix != "" {
			names = append(names, prefix)
		}
	}
	for _, r := range b.model.Relations {
		if r.Kind == meta.BelongsTo {
			names = append(names, r.Name)
		}
	}

	return names
}

func slugOf(model *meta.Model) string {
	return strings.ReplaceAll(db.TableName(model.Type.Name()), "_", "-")
}

// words turns a column's name into a heading: created_at is "Created at".
func words(name string) string {
	text := strings.ReplaceAll(name, "_", " ")
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return ""
	}

	return string(unicode.ToUpper(first)) + text[size:]
}

// A related title is named by its relationship: category.name is "Category".
func heading(c Column) string {
	if c.TypeColumn != nil {
		return words(c.Relation.Name)
	}
	if c.Relation == nil {
		return words(c.Name)
	}
	if related, err := meta.Of(c.Relation.Related); err == nil && related.Title().Name == c.Field.Name {
		return words(c.Relation.Name)
	}

	return words(c.Relation.Name + "_" + c.Field.Name)
}

func labelled(c spec.Column, tied Column) spec.Column {
	if c.Label == "" {
		c.Label = heading(tied)
	}

	return c
}
