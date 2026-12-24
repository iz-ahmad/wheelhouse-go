package problems_test

import (
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
)

func TestClosest(t *testing.T) {
	t.Parallel()

	known := []string{"title", "body", "category", "tile_x"}
	for name, want := range map[string]string{
		"titel": "title", "Titel": "title", "TITLE": "title", "bdy": "body", "categry": "category",
		"zzz": "", "": "", "t": "",
	} {
		got, ok := problems.Closest(name, known)
		if got != want || ok != (want != "") {
			t.Errorf("%q: got %q, %v", name, got, ok)
		}
	}

	if got, _ := problems.Closest("cat", []string{"bat", "hat"}); got != "bat" {
		t.Errorf("a tie goes to the earlier name, got %q", got)
	}
}
