package screens

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/conditions"
	"github.com/iz-ahmad/wheelhouse-go/internal/forms"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/layout"
)

// Form is a resource's form, tied to the model. Fields are in reading order,
// and Root has them where they are shown.
type Form struct {
	Root   spec.Node
	Fields []Field

	create, update *forms.Form
}

// Field is an input, tied to the model's fields.
type Field struct {
	spec.Field
	// Column holds the value: the amount, for money, and the foreign key, for
	// a relationship.
	Column meta.Column
	// Currency is set for a money struct.
	Currency *meta.Column
	Relation *meta.Relation
	// Related decides what the picker offers.
	Related *Screen
	// Links is set for a many-to-many relationship, which has no column.
	Links *meta.Link
	// TypeColumn and Targets are set for a morph_to relationship: the column
	// that says which model Column holds the key of, and what it may be.
	TypeColumn *meta.Column
	Targets    []Target
}

var fieldConstructors = map[spec.FieldKind]string{
	spec.TextField: "Text", spec.TextareaField: "Textarea", spec.EmailField: "Email", spec.NumberField: "Number",
	spec.DecimalField: "Decimal", spec.MoneyField: "Money", spec.SelectField: "Select", spec.ToggleField: "Toggle",
	spec.DateField: "Date", spec.DateTimeField: "DateTime", spec.BelongsField: "BelongsTo", spec.BelongsToManyField: "BelongsToMany",
	spec.MorphField: "MorphTo",
}

// Columns the panel never writes.
var systemColumns = []string{"created_at", "updated_at", "deleted_at"}

func call(f spec.Field) string {
	return fmt.Sprintf("field.%s(%q)", fieldConstructors[f.Kind], f.Name)
}

// form ties the resource's form, written or derived, to the model.
func (b builder) form(s *Screen, built []*Screen) {
	var node layout.Node
	written, ok := b.resource.(formed)
	if ok {
		if node = written.Form(); node == nil {
			b.add("Form: it returns nil.", "Return a layout, or remove the method.")

			return
		}
	} else {
		fields := b.startingFields(s, built)
		if len(fields) == 0 {
			s.CreateOff = "it has no field to fill in."

			return
		}
		node = arrange(fields)
		derived := node.Node()
		s.derivedForm = &derived
	}
	root := node.Node()

	inputs, fieldsOnly := b.fields(&root)
	if !fieldsOnly {
		return
	}
	if len(inputs) == 0 {
		b.add("Form: it has no fields.", "Add one, or remove the method.")

		return
	}

	form := &Form{}
	covered, named := map[string]bool{}, map[string]bool{}
	for _, input := range inputs {
		field, ok := b.tieField(*input, built)
		if !ok {
			continue
		}
		column := field.Column.Name
		if field.Links == nil && (covered[column] || field.TypeColumn != nil && covered[field.TypeColumn.Name]) {
			b.add(fmt.Sprintf("Form: %q is used twice.", field.Name), "Remove one.")

			continue
		}
		if named[field.Name] {
			b.add(fmt.Sprintf("Form: two fields are named %q.", field.Name), "Remove one.")

			continue
		}
		covered[column], named[field.Name] = true, true
		if field.Currency != nil {
			covered[field.Currency.Name] = true
		}
		if field.TypeColumn != nil {
			covered[field.TypeColumn.Name] = true
		}
		// The layout shows the field as tied.
		*input = field.Field
		form.Fields = append(form.Fields, field)
	}
	b.conditions(form, inputs)
	if _, table := b.resource.(tabled); table {
		b.units("Form", "Table", s.Columns, form)
	}
	if _, table := b.resource.(tabled); ok && !table {
		matchColumns(s, form)
	}
	form.Root = root
	s.Form = form
	for creating, checks := range map[bool]**forms.Form{true: &form.create, false: &form.update} {
		built, err := s.inputs(form, creating)
		if err != nil {
			b.add("Form: "+reason(err)+".", "")

			return
		}
		*checks = built
	}
	s.CreateOff = b.createOff(form, !ok)
}

// startingFields is the derived form of a resource, trimmed as it says.
func (b builder) startingFields(s *Screen, built []*Screen) []field.Field {
	var table []Column
	if _, ok := b.resource.(tabled); ok {
		table = s.Columns
	}
	fields := derivedFields(b.model, func(t reflect.Type) *Screen {
		// A morph_to relationship's interface, which any target satisfies.
		if t.Kind() == reflect.Interface {
			if found := targets(t, built); len(found) > 0 {
				return found[0].Of
			}

			return nil
		}

		return screenOf(t, built)
	}, table)
	if t, ok := b.resource.(trimmed); ok {
		except, only := t.Trim()
		fields = b.trimFields(fields, except, only)
	}

	return fields
}

// arranged is what a layout is of, for what is said about it.
type arranged struct{ source, whole, leaf string }

var (
	inAForm = arranged{"Form", "form", "field"}
	onAPage = arranged{"Detail", "page", "column"}
)

// walk checks the layout and collects its fields and columns in reading order.
func (b builder) walk(n, parent *spec.Node, of arranged, leaves *[]*spec.Node) {
	if n.Field != nil || n.Column != nil {
		*leaves = append(*leaves, n)

		return
	}
	switch {
	case n.Kind == "side" && (parent == nil || parent.Kind != "stack"):
		b.add(fmt.Sprintf("%s: layout.Side goes only directly in the %s's outermost layout.Stack.", of.source, of.whole), "")
	case n.Kind == "grid" && (n.Columns < 1 || n.Columns > 4):
		b.add(fmt.Sprintf("%s: layout.Grid(%d, …) has 1 to 4 columns.", of.source, n.Columns), "")
	}
	// An empty layout is said once, about the whole of it.
	if len(n.Children) == 0 && parent != nil {
		b.add(fmt.Sprintf("%s: a layout.%s has nothing in it.", of.source, words(n.Kind)), fmt.Sprintf("Add a %s, or remove it.", of.leaf))
	}
	titles := map[string]bool{}
	for i := range n.Children {
		child := &n.Children[i]
		if child.Kind == "tab" {
			if titles[child.Title] {
				b.add(fmt.Sprintf("%s: two tabs are titled %q.", of.source, child.Title), "Rename one.")
			}
			titles[child.Title] = true
		}
		// Only the outermost stack counts as a side card's parent.
		above := n
		if parent != nil && n.Kind == "stack" {
			above = &spec.Node{Kind: "nested"}
		}
		b.walk(child, above, of, leaves)
	}
}

// fields checks a form's layout and collects its fields in reading order. It
// reports false for a layout with a column in it, which leaves the rest too
// little to judge as a whole form.
func (b builder) fields(root *spec.Node) ([]*spec.Field, bool) {
	var leaves []*spec.Node
	b.walk(root, nil, inAForm, &leaves)
	var fields []*spec.Field
	for _, leaf := range leaves {
		if c := leaf.Column; c != nil {
			b.add(fmt.Sprintf("Form: it holds column.%s(%q).", constructor(c.Kind), c.Name),
				fmt.Sprintf("Use field.%s there.", fieldConstructors[fieldFor[c.Kind]]))

			continue
		}
		fields = append(fields, leaf.Field)
	}

	return fields, len(fields) == len(leaves)
}

// tieField finds what a field names and checks that its options fit it.
func (b builder) tieField(f spec.Field, built []*Screen) (Field, bool) {
	tied := Field{Field: f}
	source := call(f)

	moneyStruct := false
	switch f.Kind {
	case spec.BelongsField:
		if !b.tieRelation(&tied, built) {
			return Field{}, false
		}
	case spec.BelongsToManyField:
		if !b.tieLinks(&tied, built) {
			return Field{}, false
		}
	case spec.MorphField:
		if !b.tieMorph(&tied, built) {
			return Field{}, false
		}
	default:
		column, ok := b.model.Column(f.Name)
		name := f.Name
		for _, half := range []string{"_amount", "_currency"} {
			if prefix, has := strings.CutSuffix(f.Name, half); has {
				if _, _, money := b.model.Money(prefix); money {
					name, ok = prefix, false
				}
			}
		}
		if !ok {
			amount, currency, money := b.model.Money(name)
			if !money {
				b.unknown("Form", f.Name, b.model.Type, "column", b.names())

				return Field{}, false
			}
			column, tied.Currency, moneyStruct, tied.Name = amount, &currency, true, name
		}
		tied.Column = column
	}

	c := tied.Column
	if c.Secret || tied.Currency != nil && tied.Currency.Secret {
		b.secret("Form", f.Name)

		return Field{}, false
	}
	if !f.ReadOnly {
		if c.Name == b.model.Key.Name || slices.Contains(systemColumns, c.Name) {
			b.add(fmt.Sprintf("Form: %s is never written.", source), "Add ReadOnly to show it.")
		}
		at := slices.IndexFunc(b.model.Relations, func(r meta.Relation) bool { return r.Kind == meta.BelongsTo && r.ForeignKey == c.Name })
		if at >= 0 && f.Kind != spec.BelongsField && f.Kind != spec.BelongsToManyField {
			relation := b.model.Relations[at].Name
			b.add(fmt.Sprintf("Form: %s is the key of the %q relationship.", source, relation), fmt.Sprintf("Use field.BelongsTo(%q).", relation))

			return tied, true
		}
	}

	if tied.Label == "" {
		switch {
		case tied.Relation != nil:
			tied.Label = words(tied.Relation.Name)
		default:
			tied.Label = words(tied.Name)
		}
	}
	if !b.fitField(source, tied, moneyStruct) {
		return tied, true
	}
	b.fitOptions(source, &tied, moneyStruct)

	return tied, true
}

func (b builder) tieRelation(tied *Field, built []*Screen) bool {
	relation, related, ok := b.relation("Form", call(tied.Field), tied.Name, built)
	if !ok {
		return false
	}
	tied.Column, _ = b.model.Column(relation.ForeignKey)
	tied.Relation, tied.Related = &relation, related

	return true
}

// relation finds a belongs_to relationship and the resource of its model, which
// a picker needs. from and call name what asks, for the messages.
func (b builder) relation(from, call, name string, built []*Screen) (meta.Relation, *Screen, bool) {
	none := func() (meta.Relation, *Screen, bool) { return meta.Relation{}, nil, false }
	r, ok := b.model.Relation(name)
	switch {
	case !ok:
		b.unknown(from, name, b.model.Type, "relationship", b.belongsTo())

		return none()
	case r.Kind != meta.BelongsTo:
		b.add(fmt.Sprintf("%s: %s is a %s relationship, and only belongs_to is supported.", from, call, r.Kind), "")

		return none()
	}
	related, err := meta.Of(r.Related)
	if err != nil {
		b.add(fmt.Sprintf("%s: %s.", from, reason(err)), "Fix the model's struct.")

		return none()
	}
	if !b.joins(from, r, related) {
		return none()
	}
	of, ok := b.resourceOf(from, call, related, built)

	return r, of, ok
}

// resourceOf is the resource of a model a picker offers.
func (b builder) resourceOf(from, call string, related *meta.Model, built []*Screen) (*Screen, bool) {
	at := slices.IndexFunc(built, func(s *Screen) bool { return s.Model.Type == related.Type })
	if at >= 0 {
		return built[at], true
	}
	if other := slices.IndexFunc(built, func(s *Screen) bool { return s.Model.Table == related.Table }); other >= 0 {
		b.add(fmt.Sprintf("%s: %s reads the %s table as %s, but its resource is %s, whose policy couldn't apply.",
			from, call, related.Table, related.Type, built[other].Model.Type),
			fmt.Sprintf("Point the relationship at %s.", built[other].Model.Type))

		return nil, false
	}
	b.add(fmt.Sprintf("%s: %s needs a resource for %s, whose policy decides what can be picked.", from, call, related.Type),
		fmt.Sprintf("Add resource.Of[%s]() to Config.Resources.", related.Type))

	return nil, false
}

// Whether the kind of field can edit the column.
func (b builder) fitField(source string, f Field, moneyStruct bool) bool {
	// A key can be of any type.
	if f.Kind == spec.MorphField {
		return true
	}
	family := f.Column.Family
	fits, needs := true, ""
	switch f.Kind {
	case spec.TextField, spec.TextareaField, spec.EmailField:
		fits, needs = family == meta.Text || family == meta.Enum || textual(f.Column.Type), "a string"
	case spec.NumberField:
		fits, needs = family == meta.Number, "an integer or a float"
	case spec.DecimalField:
		fits, needs = family == meta.Decimal, "a numeric.Decimal"
	case spec.MoneyField:
		fits, needs = moneyStruct || family == meta.Number && !isFloat(f.Column.Type), "a money struct or an integer"
	case spec.SelectField:
		fits, needs = family == meta.Text || family == meta.Enum || family == meta.Number || family == meta.Boolean, "a string, number or bool"
	case spec.ToggleField:
		fits, needs = family == meta.Boolean, "a bool"
	case spec.DateField:
		fits, needs = family == meta.Date, "a date.Date"
	case spec.DateTimeField:
		fits, needs = family == meta.DateTime, "a time.Time"
	}
	switch {
	case moneyStruct && f.Kind != spec.MoneyField:
		b.add(fmt.Sprintf("Form: %s needs %s, but %s is a money struct.", source, needs, structField(f.Column)), "Use field.Money.")

		return false
	case !fits:
		b.add(fmt.Sprintf("Form: %s needs %s, but %s is %s.", source, needs, f.Column.Field, article(f.Column.Type)), fieldSuggestion(family))

		return false
	default:
		return true
	}
}

func fieldSuggestion(family meta.Family) string {
	name := map[meta.Family]string{
		meta.Text: "Text", meta.Enum: "Select", meta.Number: "Number", meta.Decimal: "Decimal",
		meta.Boolean: "Toggle", meta.Date: "Date", meta.DateTime: "DateTime",
	}[family]
	if name == "" {
		return ""
	}

	return "Use field." + name + "."
}

func (b builder) fitOptions(source string, f *Field, moneyStruct bool) {
	length := f.Kind == spec.TextField || f.Kind == spec.TextareaField || f.Kind == spec.EmailField
	sized := length || f.Kind == spec.NumberField || f.Kind == spec.DecimalField || f.Kind == spec.MoneyField

	for _, option := range []struct {
		name       string
		given, fit bool
	}{
		{"Min", f.Min != nil, sized},
		{"Max", f.Max != nil, sized},
		{"Regex", f.Pattern != "", length},
		{"Unique", f.Unique, f.Kind != spec.ToggleField && f.Kind != spec.MoneyField && f.Kind != spec.BelongsToManyField && f.Kind != spec.MorphField},
		{"Currency", f.Currencies != nil, f.Kind == spec.MoneyField},
		{"Cents", f.Cents, f.Kind == spec.MoneyField},
		{"Options", f.Options != nil, f.Kind == spec.SelectField},
		{"Labels", f.Labels != nil, f.Kind == spec.SelectField},
		{"Default", f.Default != nil, f.Kind != spec.BelongsToManyField && f.Kind != spec.MorphField},
	} {
		if option.given && !option.fit {
			b.add(fmt.Sprintf("Form: %s has %s, which doesn't fit a %s.", source, option.name, strings.ToLower(fieldConstructors[f.Kind])), "Remove it.")
		}
	}
	if length {
		for _, limit := range []struct {
			name  string
			value *float64
		}{{"Min", f.Min}, {"Max", f.Max}} {
			if v := limit.value; v != nil && (*v < 0 || *v != float64(int(*v))) {
				b.add(fmt.Sprintf("Form: %s has %s(%s), but a text's length is a whole number.", source, limit.name, strconv.FormatFloat(*v, 'f', -1, 64)), "")
			}
		}
		if _, err := regexp.Compile(f.Pattern); err != nil {
			b.add(fmt.Sprintf("Form: %s has the pattern %q, which doesn't compile.", source, f.Pattern), "Fix it.")
		}
	}
	if f.ReadOnly {
		for _, option := range []struct {
			name  string
			given bool
		}{{"Required", f.Required}, {"OnlyOnCreate", f.OnlyOnCreate}, {"Default", f.Default != nil}, {"Rules", f.Rules != nil}} {
			if option.given {
				b.add(fmt.Sprintf("Form: %s is ReadOnly and has %s.", source, option.name), "Remove one of them.")
			}
		}
	}

	switch f.Kind {
	case spec.BelongsToManyField, spec.MorphField:
		// No one column whose values to check.
		return
	case spec.MoneyField:
		for _, code := range f.Currencies {
			if !currencyCode.MatchString(code) {
				b.add(fmt.Sprintf("Form: %s has the currency %q.", source, code), `Write its three-letter code, such as "EUR".`)
			}
		}
		if !moneyStruct && len(f.Currencies) != 1 {
			b.add(fmt.Sprintf("Form: %s needs its currency.", source), `Add one, such as Currency("EUR").`)
		}
		if f.Default != nil {
			if _, ok := f.Default.(numeric.Decimal); !ok {
				b.add(fmt.Sprintf("Form: %s has a default that isn't a numeric.Decimal.", source), `Write it in whole units, such as numeric.MustParse("9.95").`)
			}
		}

		return
	case spec.SelectField:
		if f.Options == nil {
			f.Options = optionsOf(f.Column.Type)
			if len(f.Options) == 0 && !f.ReadOnly {
				b.add(fmt.Sprintf("Form: %s has nothing to choose from.", source),
					fmt.Sprintf("Add Options, or give %s an Options method.", meta.ValueType(f.Column.Type)))
			}
		}
	}

	want := meta.ValueType(f.Column.Type)
	wrong := func(what string, value any) {
		if !holds(want, value) {
			b.add(fmt.Sprintf("Form: %s has %s %#v, which isn't %s.", source, what, value, article(want)), "")
		}
	}
	for _, option := range f.Options {
		wrong("the option", option)
	}
	for key := range f.Labels {
		wrong("a label for", key)
	}
	if f.Default != nil {
		wrong("the default", f.Default)
	}
}

// Whether value can be stored in a column of type t: as that type, or as a
// plain constant of its kind, such as "draft" for a string type.
func holds(t reflect.Type, value any) bool {
	v := reflect.ValueOf(value)
	switch {
	case !v.IsValid():
		return false
	case v.Type() == t:
		return true
	case t == reflect.TypeFor[numeric.Decimal]() || t == reflect.TypeFor[date.Date]():
		return false
	}
	switch t.Kind() {
	case reflect.String:
		return v.Type() == reflect.TypeFor[string]()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Type() == reflect.TypeFor[int]() && !reflect.Zero(t).OverflowInt(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Type() != reflect.TypeFor[int]() {
			return false
		}
		_, err := strconv.ParseUint(strconv.FormatInt(v.Int(), 10), 10, t.Bits())

		return err == nil
	case reflect.Float32, reflect.Float64:
		return v.Type() == reflect.TypeFor[int]() || v.Type() == reflect.TypeFor[float64]()
	case reflect.Bool:
		return v.Type() == reflect.TypeFor[bool]()
	default:
		// Such as netip.Addr, written as text.
		return textual(t) && v.Kind() == reflect.String
	}
}

// What an enum type offers through Options() []T.
func optionsOf(t reflect.Type) []any {
	t = meta.ValueType(t)
	method, ok := t.MethodByName("Options")
	if !ok || method.Type.NumIn() != 1 || method.Type.NumOut() != 1 || method.Type.Out(0) != reflect.SliceOf(t) {
		return nil
	}
	given := method.Func.Call([]reflect.Value{reflect.Zero(t)})[0]
	options := make([]any, given.Len())
	for i := range options {
		options[i] = given.Index(i).Interface()
	}

	return options
}

// conditions writes each condition's values as text and refuses what couldn't
// be decided.
func (b builder) conditions(form *Form, inputs []*spec.Field) {
	names := map[string]Field{}
	for _, f := range form.Fields {
		names[f.Name] = f
	}
	reads := map[string][]string{}
	for _, input := range inputs {
		if input.VisibleWhen == nil {
			continue
		}
		written(input.VisibleWhen)
		b.compared(call(*input), *input.VisibleWhen, names)
		for _, other := range conditions.Fields(*input.VisibleWhen) {
			switch {
			case other == input.Name:
				b.add(fmt.Sprintf("Form: %s is shown by a condition on itself.", call(*input)), "")
			case names[other].Name == "":
				b.add(fmt.Sprintf("Form: %s is shown by a condition on %q, which isn't a field of the form.", call(*input), other), "")
			default:
				reads[input.Name] = append(reads[input.Name], other)
			}
		}
	}
	if circle := circle(form.Fields, reads); circle != nil {
		b.add("Form: the conditions of "+strings.Join(circle, ", ")+" go in a circle.", "Break it.")
	}
	// The form's own fields carry the same conditions as the layout's.
	for i := range form.Fields {
		for _, input := range inputs {
			if input.Name == form.Fields[i].Name {
				form.Fields[i].VisibleWhen = input.VisibleWhen
			}
		}
	}
}

// A value the field read could never have would hide its field for good.
func (b builder) compared(source string, c spec.Condition, fields map[string]Field) {
	if target, ok := fields[c.Field]; ok && target.Targets != nil {
		b.add(fmt.Sprintf("Form: %s has a condition on %q, which a condition can't read.", source, c.Field), "Remove it.")
	} else if ok && target.Links != nil {
		b.add(fmt.Sprintf("Form: %s has a condition on %q, which is a list that a condition can't read.", source, c.Field), "Remove it.")
	} else if ok {
		for _, value := range c.Values {
			if problem := misfit(target, value); problem != "" {
				b.add(fmt.Sprintf("Form: %s has a condition on %q with %#v, which %s.", source, c.Field, value, problem), "")
			}
		}
	}
	for _, of := range c.Of {
		b.compared(source, of, fields)
	}
}

// Why a field could never have the value, or nothing.
func misfit(f Field, value any) string {
	switch f.Kind {
	case spec.MoneyField, spec.DecimalField:
		if isNumber(value) {
			return ""
		}
		if f.Kind == spec.MoneyField {
			return "isn't an amount"
		}

		return "isn't a number"
	case spec.DateField:
		return timely(value, reflect.TypeFor[date.Date](), time.DateOnly, "isn't a date")
	case spec.DateTimeField:
		return timely(value, reflect.TypeFor[time.Time](), time.RFC3339Nano, "isn't a date and time")
	}

	want := meta.ValueType(f.Column.Type)
	if !holds(want, value) {
		return "isn't " + article(want)
	}
	if f.Options != nil && !slices.Contains(texts(f.Options), texts([]any{value})[0]) {
		return "isn't one of its options"
	}

	return ""
}

func isNumber(value any) bool {
	switch v := value.(type) {
	case int, float64, numeric.Decimal:
		return true
	case string:
		_, err := numeric.Parse(v)

		return err == nil
	default:
		return false
	}
}

// A date or a moment, as its type or written out.
func timely(value any, t reflect.Type, written, otherwise string) string {
	if reflect.TypeOf(value) == t {
		return ""
	}
	if text, ok := value.(string); ok {
		if _, err := time.Parse(written, text); err == nil {
			return ""
		}
	}

	return otherwise
}

func texts(options []any) []string {
	out := make([]string, len(options))
	for i, o := range options {
		if v, ok := plain(reflect.ValueOf(o)); ok {
			out[i] = format("", v)
		}
	}

	return out
}

func written(c *spec.Condition) {
	c.Texts = nil
	if len(c.Values) > 0 {
		c.Texts = texts(c.Values)
	}
	for i := range c.Of {
		written(&c.Of[i])
	}
}

// The first fields, quoted, whose conditions read each other.
func circle(fields []Field, reads map[string][]string) []string {
	var path []string
	done := map[string]bool{}
	var walk func(string) []string
	walk = func(name string) []string {
		if at := slices.Index(path, name); at >= 0 {
			var found []string
			for _, n := range path[at:] {
				found = append(found, strconv.Quote(n))
			}

			return found
		}
		if done[name] {
			return nil
		}
		path = append(path, name)
		for _, next := range reads[name] {
			if found := walk(next); found != nil {
				return found
			}
		}
		path = path[:len(path)-1]
		done[name] = true

		return nil
	}
	for _, f := range fields {
		if found := walk(f.Name); found != nil {
			return found
		}
	}

	return nil
}

// An amount read one way in the list and written another would be stored many
// times too large or small.
func (b builder) units(said, source string, columns []Column, form *Form) {
	for _, f := range form.Fields {
		for _, c := range columns {
			if c.Kind != spec.Money || c.Relation != nil || c.Field.Name != f.Column.Name {
				continue
			}
			switch {
			// A column with no currency of its own is reported by the table.
			case c.Currency == nil && c.Column.Currency == "":
			case f.Kind == spec.NumberField:
				b.add(fmt.Sprintf("%s: %s would read and write minor units, but %s shows %q as money.", said, call(f.Field), source, f.Name),
					fmt.Sprintf("Use field.Money(%q).Currency(%q).", f.Name, c.Column.Currency))
			case f.Kind != spec.MoneyField:
			case c.Cents != f.Cents:
				b.add(fmt.Sprintf("%s: %q is Cents in one of %s and Form, but not in both.", said, f.Name, source), "Add Cents to both, or remove it.")
			case f.Currency == nil && len(f.Currencies) == 1 && f.Currencies[0] != c.Column.Currency:
				b.add(fmt.Sprintf("%s: %q is in %s in %s and in %s in Form.", said, f.Name, c.Column.Currency, source, f.Currencies[0]), "Give both the same Currency.")
			}
		}
	}
}

// Why the form can't make a whole record, or nothing. A derived form that
// leaves a column out has no one to say it was meant.
// filled are columns the panel writes itself, as a table does its parent's key.
func (b builder) createOff(form *Form, derived bool, filled ...string) string {
	if b.model.FillsItself() {
		return ""
	}
	if !b.model.GeneratesKey() {
		return fmt.Sprintf(`its key %q isn't generated. Tag it db:",uuid" or db:",ulid", or fill it in a Creating hook.`, b.model.Key.Name)
	}
	written := map[string]bool{}
	for _, column := range filled {
		written[column] = true
	}
	for _, f := range form.Fields {
		if !f.ReadOnly {
			written[f.Column.Name] = true
			if f.Currency != nil {
				written[f.Currency.Name] = true
			}
			if f.TypeColumn != nil {
				written[f.TypeColumn.Name] = true
			}
		}
	}
	var missing []string
	for _, c := range b.model.Columns {
		// A written form may leave a text empty, but not a secret one.
		if b.model.NeedsValue(c) && !written[c.Name] && (derived || c.Family != meta.Text || c.Secret || points(b.model, c)) {
			missing = append(missing, c.Name)
		}
	}
	if len(missing) == 0 {
		return ""
	}

	return fmt.Sprintf(`%s: no value for a new record. Offer it in the form, tag it db:",default", or fill it in a Creating hook.`, strings.Join(missing, ", "))
}
