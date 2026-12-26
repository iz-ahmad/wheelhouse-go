package field_test

import (
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/validation/rule"

	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestEveryFieldHasItsKindAndName(t *testing.T) {
	t.Parallel()

	for kind, f := range map[spec.FieldKind]field.Field{
		"text": field.Text("a"), "textarea": field.Textarea("a"), "email": field.Email("a"), "number": field.Number("a"),
		"decimal": field.Decimal("a"), "money": field.Money("a"), "select": field.Select("a"), "toggle": field.Toggle("a"),
		"date": field.Date("a"), "datetime": field.DateTime("a"), "belongs_to": field.BelongsTo("a"),
	} {
		got := f.Node()
		if got.Kind != "field" || got.Field == nil || got.Field.Kind != kind || got.Field.Name != "a" {
			t.Errorf("%s: got %+v", kind, got)
		}
	}
}

func TestEveryOptionIsKept(t *testing.T) {
	t.Parallel()

	got := field.Text("code").Label("Code").Help("Printed on the box").Placeholder("AB-1").
		Required().Min(2).Max(8).Regex("^[A-Z]+$", "Capitals only.").Unique().Default("AB").
		Labels(map[any]string{"AB": "First"}).Currency("EUR", "USD").Cents().ReadOnly().OnlyOnCreate().
		VisibleWhen(cond.Eq("status", "live")).Rules(rule.Alpha).Spec()

	switch {
	case got.Label != "Code", got.Help != "Printed on the box", got.Placeholder != "AB-1":
	case !got.Required, got.Min == nil || *got.Min != 2, got.Max == nil || *got.Max != 8:
	case got.Pattern != "^[A-Z]+$", got.PatternMessage != "Capitals only.", !got.Unique, got.Default != "AB":
	case got.Labels["AB"] != "First", !slices.Equal(got.Currencies, []string{"EUR", "USD"}), !got.Cents:
	case !got.ReadOnly, !got.OnlyOnCreate, got.VisibleWhen == nil || got.VisibleWhen.Op != "eq", len(got.Rules) != 1:
	default:
		return
	}
	t.Errorf("got %+v", got)
}

func TestOptionsTakeASliceOrConstants(t *testing.T) {
	t.Parallel()

	statuses := []testapp.Status{testapp.Draft, testapp.Live}
	sliced := field.Select("status").Options(statuses...)
	listed := field.Select("status").Options(testapp.Draft).Options(testapp.Live)

	want := []any{testapp.Draft, testapp.Live}
	for name, f := range map[string]field.Field{"a slice": sliced, "one at a time": listed} {
		if got := f.Spec().Options; !slices.Equal(got, want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestEveryFieldMethodReturnsACopy(t *testing.T) {
	t.Parallel()

	min := 1.0
	base := field.Select("status").Options(testapp.Draft, testapp.Live, testapp.OutOfStock).Min(min)
	before := base.Spec()

	// By reflection, so that a method added later is covered too.
	value := reflect.ValueOf(base)
	for i := range value.NumMethod() {
		method, name := value.Method(i), value.Type().Method(i).Name
		if method.Type().NumOut() != 1 || method.Type().Out(0) != reflect.TypeFor[field.Field]() {
			continue
		}
		var args []reflect.Value
		for j := range method.Type().NumIn() {
			in := method.Type().In(j)
			if method.Type().IsVariadic() && j == method.Type().NumIn()-1 {
				break
			}
			switch in.Kind() {
			case reflect.String:
				args = append(args, reflect.ValueOf("x"))
			case reflect.Interface:
				args = append(args, reflect.ValueOf(any("x")))
			default:
				args = append(args, reflect.Zero(in))
			}
		}
		method.Call(args)
		if got := base.Spec(); !reflect.DeepEqual(got, before) {
			t.Fatalf("%s changed the original: %+v", name, got)
		}
	}
}

func TestASpecIsACopy(t *testing.T) {
	t.Parallel()

	labels := map[any]string{testapp.Live: "On sale"}
	codes := []string{"EUR"}
	f := field.Money("price").Labels(labels).Currency(codes...).Min(1).VisibleWhen(cond.In("status", "a"))
	labels[testapp.Draft], codes[0] = "Hidden", "XXX"

	got := f.Spec()
	got.Currencies[0], *got.Min, got.Labels[testapp.Draft] = "YYY", 9, "Changed"
	got.VisibleWhen.Values[0] = "changed"

	again := f.Spec()
	if again.Currencies[0] != "EUR" || *again.Min != 1 || len(again.Labels) != 1 || again.VisibleWhen.Values[0] != "a" {
		t.Errorf("got %+v", again)
	}
}
