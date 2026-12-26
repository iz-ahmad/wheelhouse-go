package cond_test

import (
	"reflect"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

func TestEveryConditionSaysItsOperatorFieldAndValues(t *testing.T) {
	t.Parallel()

	for want, c := range map[string]cond.Condition{
		"eq": cond.Eq("a", 1), "ne": cond.Ne("a", 1), "gt": cond.Gt("a", 1),
		"gte": cond.Gte("a", 1), "lt": cond.Lt("a", 1), "lte": cond.Lte("a", 1),
	} {
		got := c.Spec()
		if got.Op != want || got.Field != "a" || !reflect.DeepEqual(got.Values, []any{1}) {
			t.Errorf("%s: got %+v", want, got)
		}
	}
	if got := cond.In("a", 1, 2).Spec(); got.Op != "in" || !reflect.DeepEqual(got.Values, []any{1, 2}) {
		t.Errorf("in: got %+v", got)
	}
	if got := cond.Empty("a").Spec(); got.Op != "empty" || got.Field != "a" || got.Values != nil {
		t.Errorf("empty: got %+v", got)
	}
}

func TestAConditionIsACopy(t *testing.T) {
	t.Parallel()

	values := []any{"x", "y"}
	in := cond.In("a", values...)
	all := []cond.Condition{in, cond.Eq("b", 1)}
	and := cond.And(all...)
	not := cond.Not(and)

	values[0] = "changed"
	all[1] = cond.Eq("c", 2)
	leak := and.Spec()
	leak.Of[0].Values[1] = "changed"
	leak.Of[1] = spec.Condition{Op: "empty"}

	want := spec.Condition{Op: "and", Of: []spec.Condition{
		{Op: "in", Field: "a", Values: []any{"x", "y"}},
		{Op: "eq", Field: "b", Values: []any{1}},
	}}
	if got := and.Spec(); !reflect.DeepEqual(got, want) {
		t.Errorf("and: got %+v", got)
	}
	if got := not.Spec(); got.Op != "not" || len(got.Of) != 1 || !reflect.DeepEqual(got.Of[0], want) {
		t.Errorf("not: got %+v", got)
	}
	if got := cond.Or(in).Spec(); got.Op != "or" || len(got.Of) != 1 {
		t.Errorf("or: got %+v", got)
	}
}
