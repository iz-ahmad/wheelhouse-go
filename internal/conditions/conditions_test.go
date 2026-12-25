package conditions_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/conditions"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// The interface runs the same file, so the two can't disagree.
func TestCases(t *testing.T) {
	t.Parallel()

	file, err := os.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string                     `json:"name"`
		When    map[string]*spec.Condition `json:"when"`
		Values  map[string]*string         `json:"values"`
		Visible map[string]bool            `json:"visible"`
	}
	if err := json.Unmarshal(file, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%d cases: %v", len(cases), err)
	}

	for _, c := range cases {
		if got := conditions.Visible(c.When, c.Values); !maps.Equal(got, c.Visible) {
			t.Errorf("%s: got %v, want %v", c.Name, got, c.Visible)
		}
	}
}

func TestFieldsListsEveryFieldOnce(t *testing.T) {
	t.Parallel()

	eq := func(field string) spec.Condition { return spec.Condition{Op: "eq", Field: field} }
	got := conditions.Fields(spec.Condition{Op: "and", Of: []spec.Condition{
		eq("a"), {Op: "or", Of: []spec.Condition{eq("b"), eq("a")}},
	}})

	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("got %v", got)
	}
}
