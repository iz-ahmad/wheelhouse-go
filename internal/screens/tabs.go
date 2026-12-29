package screens

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

const mostTabs = 12

type tabbing interface{ Tabs() []tab.Tab }

// TabLabel is what a tab is called.
func TabLabel(t tab.Tab) string {
	if t.Text() != "" {
		return t.Text()
	}

	return words(strings.ReplaceAll(t.Name(), "-", "_"))
}

func (b builder) tabs(s *Screen) {
	written, ok := b.resource.(tabbing)
	if !ok {
		return
	}
	s.Tabs = slices.Clone(written.Tabs())
	if len(s.Tabs) > mostTabs {
		b.add(fmt.Sprintf("Tabs: it has %d tabs, and %d is the most.", len(s.Tabs), mostTabs), "Use filters for the rest.")
	}
	seen := map[string]bool{}
	for _, t := range s.Tabs {
		switch name := t.Name(); {
		case !slugPattern.MatchString(name):
			b.add(fmt.Sprintf("Tabs: the tab name %q can't be used in a URL.", name), "Use lowercase words with dashes, such as on-sale.")
		case seen[name]:
			b.add(fmt.Sprintf("Tabs: two tabs are named %q.", name), "Rename one.")
		case s.Trash && name == TrashTab:
			b.add(`Tabs: "trash" is the panel's own.`, "Give it another name.")
		case t.ModelType() != nil && t.ModelType() != b.model.Type:
			b.add(fmt.Sprintf("Tabs: the tab %q queries %s, but the resource's model is %s.", name, t.ModelType(), b.model.Type), "")
		}
		seen[t.Name()] = true
	}
}

// tab is the named tab, or else the first, which a list opens on.
func (s *Screen) tab(name string) (tab.Tab, bool) {
	if len(s.Tabs) == 0 {
		return tab.Tab{}, false
	}
	at := max(0, slices.IndexFunc(s.Tabs, func(t tab.Tab) bool { return t.Name() == name }))

	return s.Tabs[at], true
}

// hasTab says a run over all that match may name the tab. A list with a trash
// and no tabs of its own has "all" beside it.
func (s *Screen) hasTab(name string) bool {
	switch {
	case name == "", s.inTrash(name):
		return true
	case len(s.Tabs) == 0:
		return name == "all" && s.SeesTrash()
	}

	return slices.ContainsFunc(s.Tabs, func(t tab.Tab) bool { return t.Name() == name })
}

// Everything is the tab on which the list shows every record the user may see,
// and whether there is one. A list without tabs needs none.
func (s *Screen) Everything(ctx context.Context) (string, bool) {
	if len(s.Tabs) == 0 {
		return "", true
	}
	for _, t := range s.Tabs {
		if t.Narrow(ctx) == nil {
			return t.Name(), true
		}
	}

	return "", false
}

// TabCounts is how many records each tab has for the user in ctx, by name. A
// resource with NoTotal counts nothing.
func (s *Screen) TabCounts(ctx context.Context) (map[string]records.Counted, error) {
	counts := map[string]records.Counted{}
	if s.Total == resource.NoTotal {
		return counts, nil
	}
	for _, t := range s.Tabs {
		if !t.Counted() {
			continue
		}
		count, err := s.Source.Count(ctx, records.Query{Scope: s.Visible(ctx), Narrow: t.Narrow(ctx), Total: s.counting()})
		if err != nil {
			return nil, err
		}
		counts[t.Name()] = count
	}

	return counts, nil
}
