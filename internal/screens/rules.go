package screens

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/auth"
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
		var rules []validation.Rule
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
		allowed := f.Currencies
		if current := submitted(r).current[currencyName(f)].Value; current != nil && allowed != nil {
			allowed = append(slices.Clone(allowed), *current)
		}

		return []validation.Rule{paired{with: f.Name}, code{allowed: allowed}, rule.Bail}
	}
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
	related := v.field.Related
	refused := &validation.Failure{Rule: "exists"}
	if err := related.MayViewAny(ctx); err != nil {
		var denial *auth.Denial
		if errors.As(err, &denial) {
			return refused
		}

		return err
	}
	column := v.field.Relation.OwnerKey
	found, err := related.Source.ByKeys(ctx, related.Visible(ctx), column, nil, []any{f.Value})
	if err != nil || len(found) > 0 {
		return err
	}

	return refused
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
		unit = f.Other(currencyName(a.field)).String()
		if !isCode.MatchString(unit) {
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
// one. For a change, only the columns that differ are returned.
func (s *Screen) Checked(r *web.Request, current any) (db.Values, error) {
	if s.Form == nil {
		return db.Values{}, nil
	}
	input, err := r.JSON[map[string]any]()
	if err != nil {
		return nil, err
	}
	sub := submission{creating: current == nil}
	if current != nil {
		record := reflect.ValueOf(current).Elem()
		sub.current = s.Values(record)
		sub.key = fieldOf(record, s.Model.Key.Index).Interface()
	}
	r = r.WithContext(context.WithValue(r, submissionKey{}, sub))

	checks := s.Form.create
	if !sub.creating {
		checks = s.Form.update
	}
	valid, err := checks.Validate(r, s.hidden(input, sub)...)
	if err != nil {
		return nil, err
	}

	values := db.Values{}
	for _, f := range s.Form.Fields {
		given, ok := valid[f.Name]
		if !ok {
			continue
		}
		s.write(values, f, reflect.ValueOf(given), valid, sub)
	}

	return values, nil
}

// The inputs whose conditions don't hold. A condition reads what was sent, or
// what the record has for a field that can't be edited here.
func (s *Screen) hidden(input map[string]any, sub submission) []string {
	when := map[string]*spec.Condition{}
	read := map[string]*string{}
	for _, f := range s.Form.Fields {
		if f.VisibleWhen != nil {
			when[f.Name] = f.VisibleWhen
		}
		if !editable(f, sub.creating) {
			read[f.Name] = sub.current[f.Name].Value

			continue
		}
		switch given := input[f.Name].(type) {
		case nil:
		case string:
			if text := cleaned(given); text != "" {
				read[f.Name] = &text
			}
		default:
			// A JSON number, written without an exponent.
			if text, ok := plain(reflect.ValueOf(given)); ok {
				written := format("", text)
				read[f.Name] = &written
			}
		}
	}

	var hidden []string
	for name, shown := range conditions.Visible(when, read) {
		if shown {
			continue
		}
		hidden = append(hidden, name)
		at := slices.IndexFunc(s.Form.Fields, func(f Field) bool { return f.Name == name })
		if f := s.Form.Fields[at]; f.Currency != nil {
			hidden = append(hidden, currencyName(f))
		}
	}

	return hidden
}

// write adds a field's checked input to values, unless there's nothing to
// change.
func (s *Screen) write(values db.Values, f Field, given reflect.Value, valid map[string]any, sub submission) {
	value, ok := plain(given)
	target := meta.ValueType(f.Column.Type)

	if f.Kind == spec.MoneyField {
		var code *string
		if f.Currency != nil {
			code, _ = valid[currencyName(f)].(*string)
			if !same(sub, currencyName(f), code) {
				values[f.Currency.Name] = nil
				if code != nil {
					values[f.Currency.Name] = reflect.ValueOf(*code).Convert(meta.ValueType(f.Currency.Type)).Interface()
				}
			}
		}
		unit := f.only()
		if f.Currency != nil {
			unit = deref(code)
		}
		if !ok {
			s.empty(values, f, sub)

			return
		}
		places := currency.Decimals(unit, f.Cents)
		amount := value.Interface().(numeric.Decimal)
		stored, _ := minor(amount, places, target)
		if before := sub.current[f.Name].Value; !sub.creating && before != nil {
			was := f.only()
			if f.Currency != nil {
				was = deref(sub.current[currencyName(f)].Value)
			}
			if d, err := numeric.Parse(*before); err == nil {
				if old, ok := minor(d, currency.Decimals(was, f.Cents), target); ok && old.Equal(stored) {
					return
				}
			}
		}
		values[f.Column.Name] = stored.Interface()

		return
	}

	if !ok {
		s.empty(values, f, sub)

		return
	}
	stored := value.Interface()
	switch written := stored.(type) {
	case time.Time:
		stored = written.UTC()
	}
	if same(sub, f.Name, canonical(reflect.ValueOf(stored), true)) {
		return
	}
	values[f.Column.Name] = stored
}

// An empty input: NULL where the column takes it, and empty text where it
// doesn't. On a new record, a column with a default keeps it.
func (s *Screen) empty(values db.Values, f Field, sub submission) {
	c := f.Column
	if !sub.creating {
		if before := sub.current[f.Name].Value; before == nil || strings.TrimSpace(*before) == "" {
			return
		}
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
// endings are the browser's doing, not a change.
func same(sub submission, name string, text *string) bool {
	if sub.creating {
		return false
	}
	before := sub.current[name].Value
	if before == nil || text == nil {
		return before == text
	}
	tidy := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

	return tidy(*before) == tidy(*text)
}
