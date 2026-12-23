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

// Field is one input of a form.
type Field struct {
	// Name is the input's name: lowercase letters, digits and underscores,
	// starting with a letter.
	Name string
	// Label is what validation messages call the field.
	Label string
	// Type is what the input is read into.
	Type reflect.Type
	// Rules returns the field's rules for one request. It may be nil.
	Rules func(r *web.Request) []validation.Rule
}

// Form is a set of fields, ready to validate requests.
type Form struct {
	fields []Field
	// typ is a struct with one field per input. It is made once: Go never
	// frees a type made at run time.
	typ reflect.Type
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// New makes a form. It refuses names the framework couldn't validate.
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

// Validate checks the request's input against the fields that aren't hidden
// and returns their values by name. Its error is for web.Fail: it holds the
// failed rules, or ends a live validation request.
//
// For the rest of the request, a hidden field's input reads as null, and what
// a hidden list or map holds as empty values.
func (f *Form) Validate(r *web.Request, hidden ...string) (map[string]any, error) {
	hide := make(map[string]reflect.Type, len(hidden))
	for _, field := range f.fields {
		if slices.Contains(hidden, field.Name) {
			hide[field.Name] = field.Type
		}
	}
	// The framework refuses a value of the wrong type even for a field with no
	// rules, so a hidden field's input has to be replaced before binding.
	r.Transform(func(key string, value any) any {
		name, below, nested := strings.Cut(key, ".")
		typ, hidden := hide[name]
		switch {
		case !hidden:
			return value
		case !nested:
			return nil
		default:
			// Lists and maps keep their shape, since only what they hold can
			// be replaced, and the framework refuses a null item.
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

// blank is the empty value, as input would carry it, of what a value of type t
// holds at path, or nil where it holds nothing there.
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

// check gives the framework one field's rules.
type check struct {
	field   Field
	target  any
	request *web.Request
}

// FieldSpec implements validation.FieldRules.
func (c check) FieldSpec() (ptr any, rules []validation.Rule, label, invalid string) {
	if c.field.Rules != nil {
		rules = c.field.Rules(c.request)
	}

	return c.target, rules, c.field.Label, ""
}
