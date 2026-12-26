// Package forms validates forms whose fields are only known at run time, with
// the framework's own validation: its rules, messages, translations and live
// validation.
package forms

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

type Field struct {
	// Name is lowercase letters, digits and underscores, starting with a letter.
	Name  string
	Label string
	Type  reflect.Type
	// Named, when set, is the label for this request's messages.
	Named func(r *web.Request) string
	Rules func(r *web.Request) []validation.Rule
}

type Form struct {
	fields []Field
	// Built once: Go never frees a type made at run time.
	typ reflect.Type
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func New(fields ...Field) (*Form, error) {
	inputs := make([]reflect.StructField, len(fields))
	seen := map[string]bool{}
	var wrong []error

	for i, field := range fields {
		switch {
		case !namePattern.MatchString(field.Name):
			wrong = append(wrong, fmt.Errorf("forms: %q isn't a field name: use lowercase letters, digits and underscores, starting with a letter", field.Name))
		case seen[field.Name]:
			wrong = append(wrong, fmt.Errorf("forms: two fields are named %q: give each its own name", field.Name))
		case field.Type == nil:
			wrong = append(wrong, fmt.Errorf("forms: the field %q has no type: set Field.Type", field.Name))
		}
		seen[field.Name] = true

		inputs[i] = reflect.StructField{
			Name: fmt.Sprintf("F%d", i),
			Type: field.Type,
			Tag:  reflect.StructTag(fmt.Sprintf("json:%q", field.Name)),
		}
	}
	if len(wrong) > 0 {
		return nil, errors.Join(wrong...)
	}

	return &Form{fields: append([]Field(nil), fields...), typ: reflect.StructOf(inputs)}, nil
}

// Validate returns the visible fields' values. Its error is for web.Fail.
// Hidden input reads as empty for the rest of the request.
func (f *Form) Validate(r *web.Request, hidden ...string) (map[string]any, error) {
	hide := make(map[string]reflect.Type, len(hidden))
	for _, field := range f.fields {
		if slices.Contains(hidden, field.Name) {
			hide[field.Name] = field.Type
		}
	}
	// A wrong type fails binding even without rules.
	r.Transform(func(key string, value any) any {
		// No database takes these in text. Nothing left is nothing sent.
		if text, ok := value.(string); ok {
			if kept := strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", ""); kept == "" {
				value = nil
			} else {
				value = kept
			}
		}
		name, below, nested := strings.Cut(key, ".")
		typ, hidden := hide[name]
		switch {
		case !hidden:
			return value
		case !nested:
			return nil
		default:
			// The framework refuses null items, so lists and maps keep their shape.
			return blank(typ, below)
		}
	})

	target := reflect.New(f.typ)
	var checks []validation.FieldRules
	for i, field := range f.fields {
		if _, hidden := hide[field.Name]; !hidden {
			checks = append(checks, check{field: field, target: target.Elem().Field(i).Addr().Interface(), request: r})
		}
	}
	if err := r.ValidateInto(target.Interface(), checks...); err != nil {
		return nil, err
	}

	values := make(map[string]any, len(checks))
	for i, field := range f.fields {
		if _, hidden := hide[field.Name]; !hidden {
			values[field.Name] = target.Elem().Field(i).Interface()
		}
	}

	return values, nil
}

func blank(t reflect.Type, path string) any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	head, rest, _ := strings.Cut(path, ".")
	if path != "" {
		switch t.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map:
			return blank(t.Elem(), rest)
		case reflect.Struct:
			for i := range t.NumField() {
				if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name == head {
					return blank(t.Field(i).Type, rest)
				}
			}
		}
	}

	var empty any
	data, err := json.Marshal(reflect.Zero(t).Interface())
	if err != nil || json.Unmarshal(data, &empty) != nil {
		return nil
	}

	return empty
}

type check struct {
	field   Field
	target  any
	request *web.Request
}

func (c check) FieldSpec() (ptr any, rules []validation.Rule, label, invalid string) {
	if c.field.Rules != nil {
		rules = c.field.Rules(c.request)
	}

	label = c.field.Label
	if c.field.Named != nil {
		label = c.field.Named(c.request)
	}

	return c.target, rules, label, ""
}
