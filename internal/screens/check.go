package screens

import (
	"database/sql/driver"
	"encoding"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/icons"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type tabled interface{ Table() []column.Column }

type formed interface{ Form() layout.Node }

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// screen is the resource's screen, derived where the resource says nothing.
func (b builder) screen() *Screen {
	s := &Screen{Model: b.model, Source: b.resource.Records(), Singular: words(db.ColumnName(b.model.Type.Name()))}

	noTrash := false
	if m, ok := b.resource.(described); ok {
		written := m.Meta()
		s.Slug, s.Label, s.Icon, s.Group = written.Slug, written.Label, written.Icon, written.Group
		s.Count, s.Total, s.Sort = written.Count, written.Total, written.DefaultSort
		s.Paging = written.Paging
		if s.Paging < resource.NumberedPaging || s.Paging > resource.CursorPaging {
			b.add(fmt.Sprintf("Meta.Paging is %d, which isn't one of them.", s.Paging), "Use NumberedPaging or CursorPaging.")
		}
		if s.Total < resource.ExactTotal || s.Total > resource.NoTotal {
			b.add(fmt.Sprintf("Meta.Total is %d, which isn't one of them.", s.Total), "Use ExactTotal, CachedTotal, CappedTotal or NoTotal.")
		}
		s.NoDrafts, s.NoBulkDelete = written.NoDrafts, written.NoBulkDelete
		noTrash = written.NoTrash
		if written.Singular != "" {
			s.Singular = written.Singular
		}
	}
	if c, ok := b.model.DeletedAt(); ok && !noTrash {
		s.Trash, s.Source = true, s.Source.Kept(c.Name)
	}
	if s.Slug == "" {
		s.Slug = slugOf(b.model)
	}
	if s.Label == "" {
		s.Label = words(strings.ReplaceAll(slugOf(b.model), "-", "_"))
	}
	if s.Icon == "" {
		s.Icon = icons.For(slugOf(b.model))
	} else if !slices.Contains(icons.Names(), s.Icon) {
		b.unknownIcon(s.Icon)
	}
	if b.model.Key.Secret {
		b.add(fmt.Sprintf("its key %q holds a secret, so the panel can't list it.", b.model.Key.Name), "Use a key that isn't one.")
	}
	_, s.Written.Table = b.resource.(tabled)
	_, s.Written.Form = b.resource.(formed)
	s.Sort = b.sort(s.Sort, s.Paging)
	var listed []column.Column
	s.Columns, listed = b.columns()
	if s.Paging == resource.CursorPaging {
		b.filled(s)
	}
	b.totalled(s)
	if !s.Written.Table {
		for _, c := range listed {
			s.derivedTable = append(s.derivedTable, c.Spec())
		}
	}

	return s
}

// filled takes Sortable off the columns cursor pages can't sort, those that can
// be empty or a cursor holds inexactly, and refuses one the application wrote.
func (b builder) filled(s *Screen) {
	for i, c := range s.Columns {
		if !c.Sortable || c.Relation != nil || !c.Field.Nullable && !rounded(c.Field) {
			continue
		}
		if s.Written.Table {
			what, fix := "it can be empty, which cursor pages can't sort", "Remove Sortable, or make the column NOT NULL."
			if !c.Field.Nullable {
				what, fix = "cursor pages can't hold its values exactly", "Remove Sortable, or make the field a float64."
			}
			b.add(fmt.Sprintf("Table: column.%s(%q) is Sortable, but %s.", constructor(c.Kind), c.Name, what), fix)
		}
		s.Columns[i].Sortable = false
	}
}

// A float32 is rounded once it is read, so a cursor never finds its row again.
func rounded(c meta.Column) bool {
	return c.Type != nil && meta.ValueType(c.Type).Kind() == reflect.Float32
}

func (b builder) sort(written string, paging resource.Paging) string {
	cursors := paging == resource.CursorPaging
	if written == "" {
		if c, ok := b.model.Column("created_at"); ok && (!cursors || !c.Nullable) {
			return "-created_at"
		}

		return "-" + b.model.Key.Name
	}

	name := strings.TrimPrefix(written, "-")
	c, ok := b.model.Column(name)
	if amount, _, money := b.model.Money(name); money {
		c, ok = amount, true
	}
	switch {
	case !ok:
		b.unknown("DefaultSort", name, b.model.Type, "column", b.names())
	case c.Secret:
		b.secret("DefaultSort", name)
	case c.Family == meta.Other && c.Name != b.model.Key.Name:
		b.add(fmt.Sprintf("DefaultSort: %q can't be sorted by.", name), "Name a text, number or date column.")
	case cursors && c.Nullable:
		b.add(fmt.Sprintf("DefaultSort: %q can be empty, which cursor pages can't sort.", name), "Name another column, or make it NOT NULL.")
	case cursors && rounded(c):
		b.add(fmt.Sprintf("DefaultSort: cursor pages can't hold %q exactly.", name), "Name another column, or make the field a float64.")
	}

	return written
}

func (b builder) columns() ([]Column, []column.Column) {
	source := "Table"
	var listed []column.Column
	if t, ok := b.resource.(tabled); ok {
		listed = t.Table()
		if len(listed) == 0 {
			b.add("Table: it returns no columns.", "Add one, or remove the method.")

			return nil, nil
		}
	} else {
		listed = derived(b.model)
		if t, ok := b.resource.(trimmed); ok {
			except, only := t.Trim()
			if len(only) > 0 {
				source = "Only"
			}
			listed = b.trim(listed, except, only)
			if len(listed) == 0 && len(except) > 0 {
				b.add("Except: it has no columns left.", "Leave fewer out.")
			}
		}
	}

	var columns []Column
	seen := map[string]bool{}
	for _, c := range listed {
		s := c.Spec()
		if seen[s.Name] {
			b.add(fmt.Sprintf("%s: %q is listed twice.", source, s.Name), "Remove one.")
			continue
		}
		seen[s.Name] = true

		if tied, ok := b.tie(source, s); ok {
			columns = append(columns, tied)
		}
	}

	if len(columns) > 0 && columns[0].Hidden {
		b.add(fmt.Sprintf("%s: %q is the first column, the way into a record, and can't be hidden.", source, columns[0].Name),
			"Remove HiddenByDefault, or move it down.")
	}

	return columns, listed
}

// tie finds what a column names and checks that its options fit it.
func (b builder) tie(source string, s spec.Column) (Column, bool) {
	tied := Column{Column: s}
	call := fmt.Sprintf("column.%s(%q)", constructor(s.Kind), s.Name)

	if r, ok := b.model.Relation(s.Name); ok && r.Kind == meta.MorphTo {
		return b.tieMorphColumn(source, s, r)
	}

	owner, name := b.model, s.Name
	if relation, rest, related := strings.Cut(s.Name, "."); related {
		r, ok := b.model.Relation(relation)
		switch {
		case !ok:
			b.unknown(source, relation, b.model.Type, "relationship", b.belongsTo())

			return Column{}, false
		case r.Kind == meta.MorphTo:
			b.add(fmt.Sprintf("%s: %q uses a %s relationship, which a column can't show yet.", source, s.Name, r.Kind), "Remove it.")

			return Column{}, false
		case strings.Contains(rest, "."):
			b.add(fmt.Sprintf("%s: %q goes through more than one relationship.", source, s.Name), `Name one, such as "author.name".`)

			return Column{}, false
		}
		model, err := meta.Of(r.Related)
		if err != nil {
			b.add(fmt.Sprintf("%s: %s.", source, reason(err)), "Fix the model's struct.")

			return Column{}, false
		}
		if r.Kind == meta.BelongsTo {
			if !b.joins(source, r, model) {
				return Column{}, false
			}
		} else if tied.Reach, ok = b.reach(source, r); !ok {
			return Column{}, false
		} else if many(tied.Reach) && s.Kind != spec.Text {
			b.add(fmt.Sprintf("%s: %s shows several records, which only column.Text can.", source, call), "Use column.Text.")
		}
		owner, name, tied.Relation = model, rest, &r

		if s.Sortable {
			b.add(fmt.Sprintf("%s: %s can't be sorted by a related column yet.", source, call), "Remove Sortable.")
		}
		if s.Searchable {
			b.add(fmt.Sprintf("%s: %s can't be searched by a related column yet.", source, call), "Remove Searchable.")
		}
	}

	field, ok := owner.Column(name)
	moneyStruct := false
	if !ok {
		amount, currency, found := owner.Money(name)
		if !found {
			b.unknown(source, name, owner.Type, "column", columnNames(owner))

			return Column{}, false
		}
		field, tied.Currency, moneyStruct = amount, &currency, true
	}
	tied.Field = field
	if field.Secret || tied.Currency != nil && tied.Currency.Secret {
		b.secret(source, name)

		return Column{}, false
	}

	b.fit(source, call, owner, tied, moneyStruct)
	tied.Column = labelled(tied.Column, tied)

	return tied, true
}

// reach is how a relationship with its key on the related side is read.
func (b builder) reach(source string, r meta.Relation) (*meta.Link, bool) {
	link, err := meta.LinkOf(b.model, r.Name)
	if err != nil {
		b.add(fmt.Sprintf("%s: %s.", source, reason(err)), "Fix the model's struct.")

		return nil, false
	}
	if _, ok := b.model.Column(link.Local); !ok {
		b.add(fmt.Sprintf("%s: the relationship %q joins on %s.%s, which isn't a column.", source, r.Name, b.model.Type, link.Local),
			"Set local_key in the model tag.")

		return nil, false
	}

	return &link, true
}

// many reports whether a relationship can reach several records of a parent.
func many(link *meta.Link) bool {
	switch link.Kind {
	case meta.HasOne, meta.MorphOne, meta.HasOneThrough:
		return false
	default:
		return true
	}
}

// Both ends of a belongs_to have to be columns, or reading the list fails.
func (b builder) joins(source string, r meta.Relation, related *meta.Model) bool {
	if _, ok := b.model.Column(r.ForeignKey); !ok {
		b.add(fmt.Sprintf("%s: the relationship %q joins on %s.%s, which isn't a column.", source, r.Name, b.model.Type, r.ForeignKey),
			"Add the field, or set foreign_key in the model tag.")

		return false
	}
	if _, ok := related.Column(r.OwnerKey); !ok {
		b.add(fmt.Sprintf("%s: the relationship %q joins on %s.%s, which isn't a column.", source, r.Name, related.Type, r.OwnerKey),
			"Set owner_key in the model tag.")

		return false
	}

	return true
}

// What a column's kind needs of the field it shows.
func (b builder) fit(source, call string, owner *meta.Model, c Column, moneyStruct bool) {
	family := c.Field.Family
	isKey := c.Field.Name == owner.Key.Name
	integer := family == meta.Number && !isFloat(c.Field.Type)

	fits, needs := false, ""
	switch c.Kind {
	case spec.Text:
		fits, needs = family == meta.Text || family == meta.Enum || textual(c.Field.Type) || c.Display != nil || isKey && valued(c.Field.Type), "a string"
	case spec.Number:
		fits, needs = family == meta.Number, "an integer or a float"
	case spec.Decimal:
		fits, needs = family == meta.Decimal, "a numeric.Decimal"
	case spec.Money:
		fits, needs = moneyStruct || integer, "a money struct or an integer"
	case spec.Badge:
		fits, needs = family == meta.Text || family == meta.Enum || family == meta.Number || family == meta.Boolean, "a string, number or bool"
	case spec.Boolean:
		fits, needs = family == meta.Boolean, "a bool"
	case spec.Date:
		fits, needs = family == meta.Date || family == meta.DateTime, "a date.Date or a time.Time"
	case spec.DateTime:
		fits, needs = family == meta.DateTime, "a time.Time"
	}
	if moneyStruct && c.Kind != spec.Money {
		b.add(fmt.Sprintf("%s: %s needs %s, but %s is a money struct.", source, call, needs, structField(c.Field)), "Use column.Money.")
	} else if !fits {
		b.add(fmt.Sprintf("%s: %s needs %s, but %s is %s.", source, call, needs, c.Field.Field, article(c.Field.Type)), suggestion(family))
	}

	switch {
	case !c.Searchable || c.Relation != nil:
	case family != meta.Text && family != meta.Enum:
		b.add(fmt.Sprintf("%s: %s is Searchable, but only text can be searched.", source, call), "Remove Searchable.")
	case uuidColumn(owner, c.Field):
		b.add(fmt.Sprintf("%s: %s is Searchable, but a uuid column can't be searched.", source, call), "Remove Searchable.")
	}
	if c.Sortable && c.Relation == nil && !isKey && !orderable(c.Field) {
		b.add(fmt.Sprintf("%s: %s is Sortable, but its column can't be ordered.", source, call), "Remove Sortable.")
	}
	for _, tone := range unknownTones(c.Tones) {
		b.add(fmt.Sprintf("%s: %s has the tone %q.", source, call, tone), "Use column.Neutral, Positive, Warning, Negative or Info.")
	}
	if c.Since && c.Kind != spec.Date && c.Kind != spec.DateTime {
		b.add(fmt.Sprintf("%s: %s has Since, which is for dates.", source, call), "Remove it.")
	}
	if c.Cents && c.Kind != spec.Money {
		b.add(fmt.Sprintf("%s: %s has Cents, which is for Money.", source, call), "Remove it.")
	}
	if (c.Tones != nil || c.Labels != nil) && c.Kind != spec.Badge {
		b.add(fmt.Sprintf("%s: %s has Tones or Labels, which are for badges.", source, call), "Remove them.")
	}
	if code := c.Column.Currency; code != "" && !currencyCode.MatchString(code) {
		b.add(fmt.Sprintf("%s: %s has the currency %q.", source, call, code), `Write its three-letter code, such as "EUR".`)
	}
	switch {
	case c.Currency != nil || moneyStruct:
		if c.Column.Currency != "" {
			b.add(fmt.Sprintf("%s: %s has Currency, but the struct has its own.", source, call), "Remove Currency.")
		}
	case c.Kind == spec.Money && integer && c.Column.Currency == "":
		b.add(fmt.Sprintf("%s: %s needs a currency.", source, call), `Add Currency, such as Currency("EUR").`)
	case c.Column.Currency != "" && c.Kind != spec.Money && c.Kind != spec.Decimal:
		b.add(fmt.Sprintf("%s: %s has Currency, which is for Money and Decimal.", source, call), "Remove it.")
	}
}

func (b builder) unknown(source, name string, t reflect.Type, what string, known []string) {
	message := fmt.Sprintf("%s: no %s %q on %s", source, what, name, t)
	if near, ok := problems.Closest(name, known); ok {
		b.add(fmt.Sprintf("%s, did you mean %q?", message, near), "")

		return
	}
	list := "It has none."
	if len(known) > 0 {
		list = fmt.Sprintf("Its %ss are %s.", what, strings.Join(known, ", "))
	}
	b.add(message+".", list)
}

func (b builder) unknownIcon(name string) {
	if near, ok := problems.Closest(name, icons.Names()); ok {
		b.add(fmt.Sprintf("Icon: no icon %q, did you mean %q?", name, near), "")

		return
	}
	b.add(fmt.Sprintf("Icon: no icon %q.", name), "The icons are "+strings.Join(icons.Names(), ", ")+".")
}

func (b builder) secret(source, name string) {
	b.add(fmt.Sprintf("%s: %q holds a secret, so the panel never shows it.", source, name), "Remove it.")
}

func (b builder) belongsTo() []string {
	var names []string
	for _, r := range b.model.Relations {
		if r.Kind == meta.BelongsTo {
			names = append(names, r.Name)
		}
	}

	return names
}

func columnNames(model *meta.Model) []string {
	var names []string
	for _, c := range model.Columns {
		if !c.Secret {
			names = append(names, c.Name)
		}
	}

	return names
}

func constructor(kind spec.Kind) string {
	if kind == spec.DateTime {
		return "DateTime"
	}

	return words(string(kind))
}

func suggestion(family meta.Family) string {
	switch family {
	case meta.Enum:
		return "Use column.Badge."
	case meta.DateTime:
		return "Use column.DateTime."
	case meta.Other:
		return "Use column.Text with Display."
	default:
		return "Use column." + words(string(family)) + "."
	}
}

func unknownTones(given map[any]string) []string {
	var unknown []string
	for _, tone := range given {
		switch column.Tone(tone) {
		case column.Neutral, column.Positive, column.Warning, column.Negative, column.Info:
		default:
			unknown = append(unknown, tone)
		}
	}
	slices.Sort(unknown)

	return slices.Compact(unknown)
}

// Such as a key type that only the database can read and write.
func valued(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t.Implements(reflect.TypeFor[driver.Valuer]())
}

// The database has no order for JSON and the like.
func orderable(c meta.Column) bool {
	return c.Family != meta.Other || textual(c.Type)
}

// A uuid column is a type of its own in PostgreSQL, which can't be searched as text.
func uuidColumn(owner *meta.Model, c meta.Column) bool {
	_, options, _ := strings.Cut(owner.Type.FieldByIndex(c.Index).Tag.Get("db"), ",")

	return slices.Contains(strings.Split(options, ","), "uuid")
}

// Such as uuid.UUID: shown as text by its own method.
func textual(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t.Implements(reflect.TypeFor[encoding.TextMarshaler]()) && meta.FamilyOf(t) == meta.Other
}

func isFloat(t reflect.Type) bool {
	t = meta.ValueType(t)

	return t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64
}

func article(t reflect.Type) string {
	name := t.String()
	if strings.HasPrefix(name, "int") {
		return "an " + name
	}

	return "a " + name
}

// The struct that holds an embedded column: "Price" of "Price.Amount".
func structField(c meta.Column) string {
	name, _, _ := strings.Cut(c.Field, ".")

	return name
}
