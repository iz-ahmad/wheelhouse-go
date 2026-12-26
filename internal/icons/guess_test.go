package icons_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/icons"
)

func TestAnIconIsGuessedFromTheName(t *testing.T) {
	t.Parallel()

	for slug, want := range map[string]string{
		"users":       "users",
		"categories":  "folder",
		"suppliers":   "truck",
		"orders":      "shopping-cart",
		"blog-posts":  "file-text",
		"order-items": "package",
		"widgets":     "table",
		"":            "table",
	} {
		if got := icons.For(slug); got != want {
			t.Errorf("%q: got %q, want %q", slug, got, want)
		}
	}
}

func TestEveryGuessIsAnIconWeShip(t *testing.T) {
	t.Parallel()

	seen := map[string]string{}
	for icon, words := range icons.Guesses() {
		if !slices.Contains(icons.Names(), icon) {
			t.Errorf("no icon %q", icon)
		}
		for word := range strings.FieldsSeq(words) {
			if other, ok := seen[word]; ok {
				t.Errorf("%q is both %s and %s", word, other, icon)
			}
			seen[word] = icon
		}
	}
}
