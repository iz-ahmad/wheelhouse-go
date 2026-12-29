package screens_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"go.laravel.com/model"

	recordspkg "github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type tabs struct {
	ownCategories
	with []tab.Tab
	meta resource.Meta
}

func (t tabs) Tabs() []tab.Tab     { return t.with }
func (t tabs) Meta() resource.Meta { return t.meta }

func onlyNamed(name string) tab.Tab {
	return tab.Where(name, func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		return q.WhereEq("name", name)
	})
}

func TestAnUnknownTabIsTheFirst(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.Category{TeamID: 1, Name: "tools"}, &testapp.Category{TeamID: 1, Name: "toys"}, &testapp.Category{TeamID: 2, Name: "tools"})
	s := screen(t, tabs{with: []tab.Tab{tab.All(), onlyNamed("tools").Label("Hand tools")}})

	for send, want := range map[string]struct {
		tab  string
		rows int
	}{"": {"all", 2}, "nope": {"all", 2}, "all": {"all", 2}, "tools": {"tools", 1}} {
		got := list(t, a, s, screens.Request{Tab: send})
		if got.Tab != want.tab || len(got.Rows) != want.rows || got.Total.N != want.rows {
			t.Errorf("%q: tab %q with %d rows", send, got.Tab, len(got.Rows))
		}
	}
	if s.Tabs[1].Text() != "Hand tools" {
		t.Errorf("%+v", s.Tabs)
	}

	bare := list(t, a, screen(t, ownCategories{}), screens.Request{Tab: "tools"})
	if bare.Tab != "" || len(bare.Rows) != 2 {
		t.Errorf("without tabs: %q with %d rows", bare.Tab, len(bare.Rows))
	}
}

func TestTabCountsStayInTheScope(t *testing.T) {
	t.Parallel()

	a := start(t)
	create(t, a, &testapp.Category{TeamID: 1, Name: "tools"}, &testapp.Category{TeamID: 1, Name: "toys"}, &testapp.Category{TeamID: 2, Name: "tools"})
	with := []tab.Tab{tab.All(), onlyNamed("tools"), onlyNamed("toys").NoCount(), onlyNamed("games")}

	got, err := screen(t, tabs{with: with}).TabCounts(a.ctx)
	want := map[string]recordspkg.Counted{"all": {N: 2}, "tools": {N: 1}, "games": {}}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v, %v", got, err)
	}

	for _, total := range []resource.Total{resource.CachedTotal, resource.CappedTotal} {
		got, err = screen(t, tabs{with: with, meta: resource.Meta{Total: total}}).TabCounts(a.ctx)
		if err != nil || !maps.Equal(got, want) {
			t.Errorf("total %d: %v, %v", total, got, err)
		}
	}

	got, err = screen(t, tabs{with: with, meta: resource.Meta{Total: resource.NoTotal}}).TabCounts(a.ctx)
	if err != nil || len(got) != 0 {
		t.Errorf("with NoTotal: %v, %v", got, err)
	}
}

type oneTab struct{ resource.Base[testapp.Product] }

func (oneTab) Tabs() tab.Tab { return tab.All() }

type productTabs struct {
	resource.Base[testapp.Product]
	with []tab.Tab
}

func (p productTabs) Tabs() []tab.Tab { return p.with }

func TestEveryMistakeInATabSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	of := func(with ...tab.Tab) resource.Resource { return productTabs{with: with} }
	live := func(name string) tab.Tab {
		return tab.Where(name, func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] { return q })
	}
	var many []tab.Tab
	for _, name := range strings.Fields("a b c d e f g h i j k l m") {
		many = append(many, live(name))
	}

	for name, tt := range map[string]struct {
		resource resource.Resource
		says     []string
	}{
		"a name for a URL": {of(live("On Sale")),
			[]string{`Tabs: the tab name "On Sale" can't be used in a URL.`, "on-sale"}},
		"no name":   {of(tab.Tab{}), []string{`Tabs: the tab name "" can't be used in a URL.`}},
		"two names": {of(live("live"), live("live")), []string{`Tabs: two tabs are named "live".`, "Rename one."}},
		"another model": {of(onlyNamed("tools")),
			[]string{`Tabs: the tab "tools" queries testapp.Category, but the resource's model is testapp.Product.`}},
		"too many": {of(many...), []string{"Tabs: it has 13 tabs, and 12 is the most."}},
		"a method Go never calls": {oneTab{},
			[]string{"Tabs has the wrong signature", "func (oneTab) Tabs() []tab.Tab"}},
	} {
		got := built(t, tt.resource)
		for _, says := range tt.says {
			if !strings.Contains(got, says) {
				t.Errorf("%s: no %q in:\n%s", name, says, got)
			}
		}
	}
	if got := built(t, of(many[:12]...)); got != "" {
		t.Errorf("12 tabs: %s", got)
	}
	if got := build(t, of())[0].Tabs; len(got) != 0 {
		t.Errorf("no tabs: %+v", got)
	}
}
