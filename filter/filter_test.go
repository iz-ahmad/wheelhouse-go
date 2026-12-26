package filter_test

import (
	"reflect"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

func TestEveryFilterHasItsKindAndName(t *testing.T) {
	t.Parallel()

	for kind, f := range map[spec.FilterKind]filter.Filter{
		spec.SelectFilter:      filter.Select("status"),
		spec.BooleanFilter:     filter.Boolean("status"),
		spec.BelongsToFilter:   filter.BelongsTo("status"),
		spec.DateRangeFilter:   filter.DateRange("status"),
		spec.NumberRangeFilter: filter.NumberRange("status"),
	} {
		if got := f.Spec(); got.Kind != kind || got.Name != "status" {
			t.Errorf("%s: %+v", kind, got)
		}
	}
}

func TestChainingNeverChangesTheOriginal(t *testing.T) {
	t.Parallel()

	options := []any{"a", "b"}
	labels := map[any]string{"a": "First"}
	plain := filter.Select("status")
	full := plain.Label("State").Options(options...).Labels(labels).Currency("EUR").Cents()

	if got := plain.Spec(); !reflect.DeepEqual(got, spec.Filter{Name: "status", Kind: spec.SelectFilter}) {
		t.Errorf("the original changed: %+v", got)
	}

	want := spec.Filter{
		Name: "status", Label: "State", Kind: spec.SelectFilter,
		Options: []any{"a", "b"}, Labels: map[any]string{"a": "First"}, Currency: "EUR", Cents: true,
	}
	options[0], labels["a"] = "changed", "changed"
	read := full.Spec()
	read.Options[0], read.Labels["a"] = "changed", "changed"
	if got := full.Spec(); !reflect.DeepEqual(got, want) {
		t.Errorf("it shares what it was given or gave: %+v", got)
	}
}
