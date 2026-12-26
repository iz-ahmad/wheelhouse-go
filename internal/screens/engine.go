package screens

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// What the framework's search reads as text. A dedicated engine treats them alike.
var textTags = []string{"text", "prefix", "fulltext"}

// engine settles which search a screen uses, and whether that search can
// answer for its Searchable columns.
func (b builder) engine(s *Screen, configured string) {
	m, ok := b.resource.(described)
	if !ok {
		return
	}
	written := m.Meta()
	s.NoGlobalSearch = written.NoGlobalSearch
	if !written.EngineSearch {
		return
	}

	t := b.model.Type
	if _, ok := reflect.PointerTo(t).MethodByName("SearchDocument"); ok {
		b.add(fmt.Sprintf("EngineSearch can't be used with a SearchDocument method: the index holds the document's fields, not %s's columns.", t.Name()), "Remove EngineSearch.")

		return
	}

	// Checked with every engine, so a missing tag doesn't first show in production.
	searchable := false
	for _, c := range s.Columns {
		if !c.Searchable || c.Relation != nil || c.Field.Family != meta.Text && c.Field.Family != meta.Enum {
			continue
		}
		searchable = true
		switch {
		case c.Field.Name == b.model.Key.Name:
			b.add(fmt.Sprintf("EngineSearch: %q is the model's key, which a search engine doesn't match as text.", c.Name), "Remove Searchable from it.")
		case !matchesText(t.FieldByIndex(c.Field.Index).Tag.Get("search")):
			b.add(fmt.Sprintf("EngineSearch: column %q is Searchable, but its field isn't tagged to match text.", c.Name),
				fmt.Sprintf(`Add search:"text" to %s.%s.`, t.Name(), c.Field.Field))
		}
	}
	if !searchable {
		b.add("EngineSearch needs a Searchable column.", "Mark a column Searchable, or remove EngineSearch.")
	}

	switch configured {
	case "meilisearch", "typesense":
		s.Engine = configured
	case "database", "discard", "":
	default:
		b.add(fmt.Sprintf("EngineSearch works with meilisearch and typesense, not %s.", configured), "Remove EngineSearch, or change SEARCH_ENGINE.")
	}
}

func matchesText(tag string) bool {
	for option := range strings.SplitSeq(tag, ",") {
		if slices.Contains(textTags, strings.TrimSpace(option)) {
			return true
		}
	}

	return false
}
