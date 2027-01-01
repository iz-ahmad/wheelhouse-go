// Package writeout turns a derived table or form into the Go code that means
// the same.
package writeout

import (
	"fmt"
	"go/format"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

var columnFuncs = map[spec.Kind]string{
	spec.Text: "Text", spec.Number: "Number", spec.Decimal: "Decimal", spec.Money: "Money",
	spec.Badge: "Badge", spec.Boolean: "Boolean", spec.Date: "Date", spec.DateTime: "DateTime",
}

var fieldFuncs = map[spec.FieldKind]string{
	spec.TextField: "Text", spec.TextareaField: "Textarea", spec.EmailField: "Email", spec.NumberField: "Number",
	spec.DecimalField: "Decimal", spec.MoneyField: "Money", spec.SelectField: "Select", spec.ToggleField: "Toggle",
	spec.DateField: "Date", spec.DateTimeField: "DateTime", spec.BelongsField: "BelongsTo", spec.BelongsToManyField: "BelongsToMany",
	spec.MorphField: "MorphTo",
}

// only refuses a value with anything set that isn't written, so that nothing is
// ever dropped without a word.
func only(value any, what string, written ...string) error {
	v := reflect.ValueOf(value)
	for _, f := range reflect.VisibleFields(v.Type()) {
		if !slices.Contains(written, f.Name) && !v.FieldByIndex(f.Index).IsZero() {
			return fmt.Errorf("wheelhouse: %s has %s set, which can't be written out: write the method yourself", what, f.Name)
		}
	}

	return nil
}

// Table is the source of a resource's Table method.
func Table(receiver string, columns []spec.Column) (string, error) {
	var out strings.Builder
	fmt.Fprintf(&out, "// Table is the resource's list.\nfunc (%s) Table() []column.Column {\nreturn []column.Column{\n", receiver)
	for _, c := range columns {
		what := "the column " + strconv.Quote(c.Name)
		if err := only(c, what, "Name", "Kind", "Sortable", "Searchable", "Since", "Currency", "Cents"); err != nil {
			return "", err
		}
		function, ok := columnFuncs[c.Kind]
		if !ok {
			return "", fmt.Errorf("wheelhouse: %s is a %q column, which can't be written out", what, c.Kind)
		}
		fmt.Fprintf(&out, "column.%s(%q)", function, c.Name)
		if c.Currency != "" {
			fmt.Fprintf(&out, ".Currency(%q)", c.Currency)
		}
		for _, option := range []struct {
			set  bool
			call string
		}{{c.Cents, ".Cents()"}, {c.Since, ".Since()"}, {c.Sortable, ".Sortable()"}, {c.Searchable, ".Searchable()"}} {
			if option.set {
				out.WriteString(option.call)
			}
		}
		out.WriteString(",\n")
	}
	out.WriteString("}\n}\n")

	return formatted(out.String())
}

// Form is the source of a resource's Form method.
func Form(receiver string, form spec.Node) (string, error) {
	var out strings.Builder
	fmt.Fprintf(&out, "// Form is the resource's form.\nfunc (%s) Form() layout.Node {\nreturn ", receiver)
	if err := node(&out, form); err != nil {
		return "", err
	}
	out.WriteString("\n}\n")

	return formatted(out.String())
}

func node(out *strings.Builder, n spec.Node) error {
	if err := only(n, "the layout."+n.Kind, "Kind", "Columns", "Field", "Children"); err != nil {
		return err
	}
	switch n.Kind {
	case "field":
		return field(out, *n.Field)
	case "stack":
		out.WriteString("layout.Stack(\n")
	case "side":
		out.WriteString("layout.Side(\n")
	case "grid":
		fmt.Fprintf(out, "layout.Grid(%d,\n", n.Columns)
	default:
		return fmt.Errorf("wheelhouse: a layout.%s can't be written out: write the method yourself", n.Kind)
	}
	for _, child := range n.Children {
		if err := node(out, child); err != nil {
			return err
		}
		out.WriteString(",\n")
	}
	out.WriteString(")")

	return nil
}

func field(out *strings.Builder, f spec.Field) error {
	what := "the field " + strconv.Quote(f.Name)
	if err := only(f, what, "Name", "Kind", "Required", "Max", "Currencies", "Cents"); err != nil {
		return err
	}
	function, ok := fieldFuncs[f.Kind]
	if !ok {
		return fmt.Errorf("wheelhouse: %s is a %q field, which can't be written out", what, f.Kind)
	}
	fmt.Fprintf(out, "field.%s(%q)", function, f.Name)
	if len(f.Currencies) > 0 {
		codes := make([]string, len(f.Currencies))
		for i, code := range f.Currencies {
			codes[i] = strconv.Quote(code)
		}
		fmt.Fprintf(out, ".Currency(%s)", strings.Join(codes, ", "))
	}
	if f.Cents {
		out.WriteString(".Cents()")
	}
	if f.Max != nil {
		fmt.Fprintf(out, ".Max(%s)", strconv.FormatFloat(*f.Max, 'f', -1, 64))
	}
	if f.Required {
		out.WriteString(".Required()")
	}

	return nil
}

func formatted(code string) (string, error) {
	out, err := format.Source([]byte(code))

	return string(out), err
}
