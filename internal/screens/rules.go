package screens

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/conditions"
	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
	"github.com/iz-ahmad/wheelhouse-go/internal/forms"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// What a request's rules need to know about it.
type submission struct {
	creating bool
	// What the record being changed has now.
	current map[string]Value
	key     any
	// The inputs sent as the record has them. A record may hold what the rules
	// refuse today, so these aren't checked by them or written again.
	untouched map[string]bool
	// What the record's pickers hold.
	links map[string]picked
}

type submissionKey struct{}

func submitted(r *web.Request) submission {
	s, _ := r.Value(submissionKey{}).(submission)

	return s
}

// Whether the field is on the create page, or on the edit one.
func editable(f Field, creating bool) bool {
	return !f.ReadOnly && (creating || !f.OnlyOnCreate)
}

// inputs builds the form that checks a create or an update.
func (s *Screen) inputs(form *Form, creating bool) (*forms.Form, error) {
	var fields []forms.Field
	for _, f := range form.Fields {
		if !editable(f, creating) {
			continue
		}
		fields = append(fields, forms.Field{
			Name: f.Name, Label: f.Label, Named: attribute(f.Label, ""),
			Type: reflect.PointerTo(inputType(f)), Rules: s.rules(f, creating),
		})
		if f.Kind == spec.MoneyField && f.Currency != nil {
			fields = append(fields, forms.Field{
				Name: currencyName(f), Label: f.Label, Named: attribute(f.Label, "currency"),
				Type: reflect.TypeFor[*string](), Rules: currencyRules(f),
			})
		}
	}

	return forms.New(fields...)
}

func inputType(f Field) reflect.Type {
	switch f.Kind {
	case spec.BelongsToManyField:
		return reflect.TypeFor[[]string]()
	case spec.MorphField:
		return reflect.TypeFor[string]()
	case spec.MoneyField, spec.DecimalField:
		return reflect.TypeFor[numeric.Decimal]()
	case spec.DateField:
		return reflect.TypeFor[date.Date]()
	case spec.DateTimeField:
		return reflect.TypeFor[time.Time]()
	default:
		return meta.ValueType(f.Column.Type)
	}
}

// A label inside a sentence starts in lower case, unless its first word has
// another capital.
func attribute(label, suffix string) func(*web.Request) string {
	return func(r *web.Request) string {
		text := lang.Get(r, label)
		first, _, _ := strings.Cut(text, " ")
		if runes := []rune(first); len(runes) > 0 && !slices.ContainsFunc(runes[1:], unicode.IsUpper) {
			text = string(unicode.ToLower(runes[0])) + strings.TrimPrefix(text, string(runes[0]))
		}
		if suffix != "" {
			text += " " + lang.Get(r, suffix)
		}

		return text
	}
}

// Whether the column can't be left empty, whatever the form says.
func needs(f Field, creating bool) bool {
	c := f.Column
	return !c.Nullable && c.Family != meta.Text && (!creating || !c.HasDefault)
}

func (s *Screen) rules(f Field, creating bool) func(*web.Request) []validation.Rule {
	return func(r *web.Request) []validation.Rule {
		// The application's own rules may compare with what did change.
		if submitted(r).untouched[f.Name] {
			return append(slices.Clone(f.Rules), rule.Bail)
		}

		var rules []validation.Rule
		if f.Targets != nil {
			// A pair of columns, neither of which an empty text fits.
			if f.Required || !f.Column.Nullable || !f.TypeColumn.Nullable {
				rules = append(rules, rule.Required)
			}
			current := submitted(r).current[f.Name].Value

			return append(append(rules, f.Rules...), morphable{model: s.Model, field: f, current: current}, rule.Bail)
		}
		if f.Links != nil {
			if f.Required {
				rules = append(rules, rule.Required)
			}
			rules = append(append(rules, rule.Max(MostSelected)), f.Rules...)

			return append(rules, linkable{field: f}, rule.Bail)
		}
		if f.Required || needs(f, creating) {
			rules = append(rules, rule.Required)
		}
		if f.Kind == spec.EmailField {
			rules = append(rules, rule.Email)
		}
		length := f.Kind == spec.TextField || f.Kind == spec.TextareaField || f.Kind == spec.EmailField
		if f.Min != nil {
			if length {
				rules = append(rules, rule.Min(int(*f.Min)))
			} else {
				rules = append(rules, rule.Min(*f.Min))
			}
		}
		if f.Max != nil {
			if length {
				rules = append(rules, rule.Max(int(*f.Max)))
			} else {
				rules = append(rules, rule.Max(*f.Max))
			}
		}
		if f.Pattern != "" {
			pattern := rule.Regex(f.Pattern)
			if f.PatternMessage != "" {
				pattern = pattern.Message(lang.Get(r, f.PatternMessage))
			}
			rules = append(rules, pattern)
		}
		current := submitted(r).current[f.Name].Value
		switch f.Kind {
		case spec.SelectField:
			rules = append(rules, option{allowed: texts(f.Options), current: current})
		case spec.MoneyField:
			rules = append(rules, amount{field: f})
		}
		rules = append(rules, f.Rules...)
		if f.Unique {
			unique := rule.Unique(s.Model.Table, f.Column.Name)
			if key := submitted(r).key; key != nil {
				column := s.Model.Key.Name
				unique = unique.WhereGroup(func(q *db.Query) *db.Query { return q.Where(column, "<>", key) })
			}
			if s.Trash {
				rules = append(rules, takenInTrash{screen: s, column: f.Column.Name, key: submitted(r).key})
			}
			rules = append(rules, unique)
		}
		if f.Kind == spec.BelongsField {
			rules = append(rules, visible{field: f, current: current})
		}

		return append(rules, rule.Bail)
	}
}

func currencyRules(f Field) func(*web.Request) []validation.Rule {
	return func(r *web.Request) []validation.Rule {
		if submitted(r).untouched[currencyName(f)] {
			return []validation.Rule{rule.Bail}
		}

		allowed := f.Currencies
		if current := submitted(r).current[currencyName(f)].Value; current != nil && allowed != nil {
			allowed = append(slices.Clone(allowed), *current)
		}

		return []validation.Rule{paired{with: f.Name}, code{allowed: allowed}, rule.Bail}
	}
}

// takenInTrash says so when a unique value is held by a record in the trash and
// by no other, which the person couldn't find.
type takenInTrash struct {
	screen *Screen
	column string
	key    any
}

func (t takenInTrash) Validate(ctx context.Context, f validation.Field) error {
	live, err := t.screen.Source.Holds(ctx, t.column, f.Value, t.key)
	if err != nil || live {
		return err
	}
	trashed, err := t.screen.Source.Trash().Holds(ctx, t.column, f.Value, t.key)
	if err != nil || !trashed {
		return err
	}

	return &validation.Failure{Rule: "unique", Message: lang.Get(ctx, "The :attribute has already been taken, by a record in the trash.")}
}

// A select takes its options, and what the record already has.
type option struct {
	allowed []string
	current *string
}

func (o option) Validate(_ context.Context, f validation.Field) error {
	value := f.String()
	if slices.Contains(o.allowed, value) || o.current != nil && *o.current == value {
		return nil
	}

	return &validation.Failure{Rule: "in"}
}

// A relationship takes a record the user may see, or the one it already has.
type visible struct {
	field   Field
	current *string
}

func (v visible) Validate(ctx context.Context, f validation.Field) error {
	if v.current != nil && *v.current == f.String() {
		return nil
	}
	found, err := v.field.pickable(ctx, nil, f.Value)
	if err != nil || len(found) > 0 {
		return err
	}

	return &validation.Failure{Rule: "exists"}
}

// Both halves of a money struct are given, or neither.
type paired struct{ with string }

func (paired) Implicit() bool { return true }

func (p paired) Validate(_ context.Context, f validation.Field) error {
	if f.Empty() && !f.Other(p.with).Empty() {
		return &validation.Failure{Rule: "required"}
	}

	return nil
}

var isCode = regexp.MustCompile(`^[A-Z]{3}$`)

type code struct{ allowed []string }

func (c code) Validate(_ context.Context, f validation.Field) error {
	value := f.String()
	if c.allowed != nil && slices.Contains(c.allowed, value) || c.allowed == nil && isCode.MatchString(value) {
		return nil
	}

	return &validation.Failure{Rule: "in"}
}

// An amount has no more decimals than its currency, and fits its column.
type amount struct{ field Field }

func (a amount) Validate(_ context.Context, f validation.Field) error {
	given, ok := f.Value.(numeric.Decimal)
	if !ok {
		return nil
	}
	unit := a.field.only()
	if a.field.Currency != nil {
		// A missing currency is refused on its own input.
		if unit = f.Other(currencyName(a.field)).String(); unit == "" {
			return nil
		}
	}
	places := currency.Decimals(unit, a.field.Cents)
	if !given.Equal(given.Round(places)) {
		allowed := "0"
		if places > 0 {
			allowed = "0-" + strconv.Itoa(places)
		}

		return &validation.Failure{Rule: "decimal", Replace: map[string]string{"decimal": allowed}}
	}
	if _, ok := minor(given, places, meta.ValueType(a.field.Column.Type)); !ok {
		return &validation.Failure{Message: "The :attribute field is out of range."}
	}

	return nil
}

// minor is an amount in minor units, as the column's type, when it fits.
func minor(d numeric.Decimal, places int, t reflect.Type) (reflect.Value, bool) {
	text := d.Mul(numeric.MustParse("1" + strings.Repeat("0", places))).Round(0).String()
	out := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, t.Bits())
		out.SetInt(n)

		return out, err == nil
	default:
		n, err := strconv.ParseUint(text, 10, t.Bits())
		out.SetUint(n)

		return out, err == nil
	}
}

// Text as every database takes it.
func cleaned(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

// Checked is what the request asks to write, by column, checked against the
// form's rules. current is the record being changed, a *T, or nil for a new
// one. For a change, only the columns that differ are returned. fixed are
// columns the panel writes itself, such as a parent's key: their fields aren't
// read, and a new record gets the values.
func (s *Screen) Checked(r *web.Request, current any, fixed db.Values) (db.Values, error) {
	values, _, err := s.checked(r, current, fixed)

	return values, err
}

// checked is Checked with the keys each picker is to hold, by its name.
func (s *Screen) checked(r *web.Request, current any, fixed db.Values) (db.Values, map[string][]any, error) {
	if s.Form == nil {
		return db.Values{}, nil, nil
	}
	input, err := r.JSON[map[string]any]()
	if err != nil {
		return nil, nil, err
	}
	sub := submission{creating: current == nil}
	if current != nil {
		record := reflect.ValueOf(current).Elem()
		sub.current = s.Values(record)
		sub.key = fieldOf(record, s.Model.Key.Index).Interface()
		if sub.links, err = s.held(r, current); err != nil {
			return nil, nil, err
		}
	}
	// A condition reads what the panel fills in, though the request leaves it out.
	read := make(map[string]any, len(input)+len(fixed))
	maps.Copy(read, input)
	input = read
	for _, f := range s.Form.Fields {
		value, ok := fixed[f.Column.Name]
		switch {
		// The panel writes both columns itself, and reads no value for them.
		case !ok || f.Targets != nil:
		case sub.creating:
			input[f.Name] = value
		case sub.current[f.Name].Value != nil:
			input[f.Name] = *sub.current[f.Name].Value
		}
	}
	hidden := s.Form.hidden(input, sub)
	for _, f := range s.Form.Fields {
		_, keyed := fixed[f.Column.Name]
		typed := false
		if f.TypeColumn != nil {
			_, typed = fixed[f.TypeColumn.Name]
		}
		if keyed || typed {
			hidden = append(hidden, f.Name)
		}
		// A save that names no list leaves it, and one too long to show is
		// changed only through its table.
		if f.Links != nil && !sub.creating && (input[f.Name] == nil || sub.links[f.Name].over) {
			hidden = append(hidden, f.Name)
		}
	}
	sub.untouched = s.untouched(input, sub, hidden)
	r = r.WithContext(context.WithValue(r, submissionKey{}, sub))

	checks := s.Form.create
	if !sub.creating {
		checks = s.Form.update
	}
	valid, err := checks.Validate(r, hidden...)
	if err != nil {
		return nil, nil, err
	}

	values, links := db.Values{}, map[string][]any{}
	for _, f := range s.Form.Fields {
		given, ok := valid[f.Name]
		if !ok || sub.untouched[f.Name] {
			continue
		}
		if f.Links != nil {
			if texts, _ := given.(*[]string); texts != nil {
				links[f.Name], _ = f.chosen(*texts)
			}

			continue
		}
		if err := s.write(values, f, reflect.ValueOf(given), valid, sub); err != nil {
			return nil, nil, err
		}
	}
	if sub.creating {
		maps.Copy(values, fixed)
	}

	return values, links, nil
}

// The input as text, or nil when it is empty.
func sent(given any) *string {
	switch given := given.(type) {
	case nil:
		return nil
	case string:
		if text := cleaned(given); text != "" {
			return &text
		}

		return nil
	default:
		// A JSON number, written without an exponent.
		value, ok := plain(reflect.ValueOf(given))
		if !ok {
			return nil
		}
		text := format("", value)

		return &text
	}
}

func (form *Form) conditions() map[string]*spec.Condition {
	when := map[string]*spec.Condition{}
	for _, f := range form.Fields {
		if f.VisibleWhen != nil {
			when[f.Name] = f.VisibleWhen
		}
	}

	return when
}

// The inputs whose conditions don't hold. A condition reads what was sent, or
// what the record has for a field that can't be edited here.
func (form *Form) hidden(input map[string]any, sub submission) []string {
	read := map[string]*string{}
	for _, f := range form.Fields {
		// No condition reads a list.
		if f.Links != nil {
			continue
		}
		if editable(f, sub.creating) {
			read[f.Name] = sent(input[f.Name])
		} else {
			read[f.Name] = sub.current[f.Name].Value
		}
	}

	var hidden []string
	for name, shown := range conditions.Visible(form.conditions(), read) {
		if shown {
			continue
		}
		hidden = append(hidden, name)
		at := slices.IndexFunc(form.Fields, func(f Field) bool { return f.Name == name })
		if f := form.Fields[at]; f.Currency != nil {
			hidden = append(hidden, currencyName(f))
		}
	}

	return hidden
}

// A field that a change brings into view is checked, changed or not.
func (s *Screen) untouched(input map[string]any, sub submission, hidden []string) map[string]bool {
	out := map[string]bool{}
	if sub.creating {
		return out
	}
	read := map[string]*string{}
	for _, f := range s.Form.Fields {
		read[f.Name] = sub.current[f.Name].Value
	}
	before := conditions.Visible(s.Form.conditions(), read)

	for _, f := range s.Form.Fields {
		if shown, conditional := before[f.Name]; conditional && !shown || slices.Contains(hidden, f.Name) {
			continue
		}
		if f.Links != nil {
			out[f.Name] = kept(input[f.Name], sub.links[f.Name])

			continue
		}
		// An amount and its currency are one value.
		names := []string{f.Name}
		if name := f.CurrencyInput(); name != "" {
			names = append(names, name)
		}
		if !slices.ContainsFunc(names, func(name string) bool { return !same(sub, name, sent(input[name])) }) {
			for _, name := range names {
				out[name] = true
			}
		}
	}

	return out
}

// write adds a field's checked input to values, unless there's nothing to
// change.
func (s *Screen) write(values db.Values, f Field, given reflect.Value, valid map[string]any, sub submission) error {
	value, ok := plain(given)
	target := meta.ValueType(f.Column.Type)

	if f.Kind == spec.MoneyField {
		var code *string
		if f.Currency != nil {
			code, _ = valid[currencyName(f)].(*string)
			switch {
			case same(sub, currencyName(f), code):
			case code == nil:
				s.empty(values, *f.Currency, currencyName(f), sub)
			default:
				values[f.Currency.Name] = reflect.ValueOf(*code).Convert(meta.ValueType(f.Currency.Type)).Interface()
			}
		}
		unit := f.only()
		if f.Currency != nil {
			unit = deref(code)
		}
		if !ok {
			s.empty(values, f.Column, f.Name, sub)

			return nil
		}
		places := currency.Decimals(unit, f.Cents)
		amount := value.Interface().(numeric.Decimal)
		stored, fits := minor(amount, places, target)
		if !fits {
			return fmt.Errorf("wheelhouse: %s doesn't fit its column", f.Name)
		}
		if before := sub.current[f.Name].Value; !sub.creating && before != nil {
			was := f.only()
			if f.Currency != nil {
				was = deref(sub.current[currencyName(f)].Value)
			}
			if d, err := numeric.Parse(*before); err == nil {
				if old, ok := minor(d, currency.Decimals(was, f.Cents), target); ok && old.Equal(stored) {
					return nil
				}
			}
		}
		values[f.Column.Name] = stored.Interface()

		return nil
	}

	if f.Targets != nil {
		s.writeMorph(values, f, value, ok, sub)

		return nil
	}
	if !ok {
		s.empty(values, f.Column, f.Name, sub)

		return nil
	}
	stored := value.Interface()
	switch written := stored.(type) {
	case time.Time:
		stored = written.UTC()
	}
	if same(sub, f.Name, canonical(reflect.ValueOf(stored), true)) {
		return nil
	}
	values[f.Column.Name] = stored

	return nil
}

// writeMorph writes the two columns of a morph_to field, whose value has passed
// its rule.
func (s *Screen) writeMorph(values db.Values, f Field, value reflect.Value, given bool, sub submission) {
	if !given {
		s.empty(values, *f.TypeColumn, f.Name, sub)
		s.empty(values, f.Column, f.Name, sub)

		return
	}
	text := value.String()
	if same(sub, f.Name, &text) {
		return
	}
	target, written, _ := f.target(text)
	key, _ := parseKey(s.Model, f.Column, written)
	values[f.TypeColumn.Name] = reflect.ValueOf(target.Name).Convert(meta.ValueType(f.TypeColumn.Type)).Interface()
	if into := meta.ValueType(f.Column.Type); reflect.TypeOf(key).ConvertibleTo(into) {
		key = reflect.ValueOf(key).Convert(into).Interface()
	}
	values[f.Column.Name] = key
}

// An empty input: NULL where the column takes it, and empty text where it
// doesn't. On a new record, a column with a default keeps it.
func (s *Screen) empty(values db.Values, c meta.Column, name string, sub submission) {
	if !sub.creating && same(sub, name, nil) {
		return
	}
	switch {
	case c.Nullable:
		values[c.Name] = nil
	case c.HasDefault:
	case c.Family == meta.Text:
		values[c.Name] = reflect.Zero(meta.ValueType(c.Type)).Interface()
	}
}

// Whether text is what the record already has. Surrounding space and line
// endings are the browser's doing, and no value and empty text look alike in
// an input, so neither is a change.
func same(sub submission, name string, text *string) bool {
	if sub.creating {
		return false
	}
	tidy := func(s *string) string { return strings.TrimSpace(strings.ReplaceAll(deref(s), "\r\n", "\n")) }

	return tidy(sub.current[name].Value) == tidy(text)
}
