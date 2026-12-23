package problems_test

import (
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
)

func TestAnEmptyListIsNoError(t *testing.T) {
	t.Parallel()

	var list problems.List

	if err := list.Err(); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

func TestEveryProblemIsReportedAtOnce(t *testing.T) {
	t.Parallel()

	var list problems.List
	list.Add("Config.Path", "it is wrong.", "Fix it.")

	want := "wheelhouse: 1 problem stops the panel from starting:\n  - Config.Path: it is wrong. Fix it."
	if got := list.Err().Error(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	list.Add("Config.Brand.Name", "it is wrong too.", "Fix that.")

	want = "wheelhouse: 2 problems stop the panel from starting:\n  - Config.Path: it is wrong. Fix it.\n  - Config.Brand.Name: it is wrong too. Fix that."
	if got := list.Err().Error(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
