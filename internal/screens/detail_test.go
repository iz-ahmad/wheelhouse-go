package screens_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// shown is a product resource with a page to read a record on.
type shown struct {
	products
	page layout.Node
}

func (s shown) Detail() layout.Node { return s.page }

type shownWithoutView struct{ shown }

func (shownWithoutView) Policy() policy.Policy {
	yes := func(context.Context, *testapp.User) error { return nil }

	return policy.For[testapp.User, testapp.Product]{
		AllRecords: true,
		ViewAny:    func() auth.Ability[testapp.User] { return yes },
	}
}

// shownActive shows its users the active products only.
type shownActive struct{ shown }

func (shownActive) Policy() policy.Policy {
	yes := func(context.Context, *testapp.User) error { return nil }

	return policy.For[testapp.User, testapp.Product]{
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.WhereEq("active", true)
		},
		ViewAny: func() auth.Ability[testapp.User] { return yes },
		View:    func(*testapp.Product) auth.Ability[testapp.User] { return yes },
	}
}

type shownMeetings struct {
	meetings
	page layout.Node
}

func (s shownMeetings) Detail() layout.Node { return s.page }

type shownUsers struct{ resource.Base[testapp.User] }

func (shownUsers) Form() layout.Node { return field.Email("email") }

func (shownUsers) Detail() layout.Node { return column.Text("email").Editable() }

type wrongDetail struct{ resource.Base[testapp.Product] }

func (wrongDetail) Detail() string { return "" }

func page(nodes ...layout.Node) shown {
	return shown{products: allOfProduct(), page: layout.Stack(nodes...)}
}

func TestEveryMistakeWithADetailSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	name := column.Text("name")
	stock := column.Number("stock").Editable()
	with := func(fields ...layout.Node) shown {
		return shown{products: inForm(append([]layout.Node{field.Text("name")}, fields...)...), page: layout.Stack(name, stock)}
	}

	for what, tt := range map[string]struct {
		resource resource.Resource
		want     []string
	}{
		"a field": {page(field.Text("name")), []string{
			`Detail: it holds field.Text("name").`, "Use column.Text there. The form has the fields.",
		}},
		"a column in the form": {shown{products: inForm(column.Text("name")), page: name}, []string{
			`Form: it holds column.Text("name").`, "Use field.Text there.",
		}},
		"sortable": {page(name.Sortable()), []string{
			`Detail: column.Text("name") is Sortable, which is for a list.`, "Remove Sortable.",
		}},
		"searchable": {page(name.Searchable()), []string{`Detail: column.Text("name") is Searchable, which is for a list.`}},
		"hidden": {page(name, column.Number("stock").HiddenByDefault()), []string{
			`Detail: column.Number("stock") is HiddenByDefault, which is for a list.`,
		}},
		"a total": {page(column.Number("stock").Sum()), []string{
			`Detail: column.Number("stock") has Sum, which is for a list.`, "Remove Sum.",
		}},
		"twice": {page(name, name), []string{`Detail: "name" is used twice. Remove one.`}},
		"no columns": {shown{products: allOfProduct(), page: layout.Stack()}, []string{
			"Detail: it has no columns.", "Add one, or remove the method.",
		}},
		"nil": {shown{products: allOfProduct()}, []string{"Detail: it returns nil."}},
		"an unknown column": {page(column.Text("nme")), []string{
			`Detail: no column "nme" on testapp.Product, did you mean "name"?`,
		}},
		"the wrong kind": {page(column.Date("name")), []string{`Detail: column.Date("name") needs`}},
		"an empty box":   {page(name, layout.Section("Empty")), []string{"Detail: a layout.Section has nothing in it."}},
		"a side inside": {page(layout.Section("s", layout.Side(name))), []string{
			"Detail: layout.Side goes only directly in the page's outermost layout.Stack.",
		}},
		"two tabs alike": {page(layout.Tabs(layout.Tab("A", name), layout.Tab("A", column.Number("stock")))), []string{
			`Detail: two tabs are titled "A".`,
		}},
		"no field": {with(), []string{
			`Detail: column.Number("stock") is Editable, but the form has no field for it.`,
			`Add field.Number("stock") to Form, or remove Editable.`,
		}},
		"no field for a relationship": {shown{products: inForm(field.Text("name")), page: column.Text("category.name").Editable()}, []string{
			`Detail: column.Text("category.name") is Editable, but the form has no field for it.`,
			`Add field.BelongsTo("category") to Form, or remove Editable.`,
		}},
		"read only": {with(field.Number("stock").ReadOnly()), []string{
			`Detail: column.Number("stock") is Editable, but its field is ReadOnly.`,
		}},
		"only on create": {with(field.Number("stock").OnlyOnCreate()), []string{
			`Detail: column.Number("stock") is Editable, but its field is OnlyOnCreate.`,
		}},
		"cents in one": {page(column.Money("price").Cents()), []string{
			`Detail: "price" is Cents in one of Detail and Form, but not in both.`,
		}},
		"the wrong signature": {wrongDetail{}, []string{
			"Detail has the wrong signature, so it is never called.", "Write: func (wrongDetail) Detail() layout.Node",
		}},
	} {
		got := startupProblems(tt.resource, true)
		for _, want := range tt.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: got %q, want %q", what, got, want)
			}
		}
	}

	for what, tt := range map[string]struct {
		resource resource.Resource
		want     string
	}{
		"no view": {shownWithoutView{page(name)}, "Detail: the policy has no View, so nobody could open it."},
		"no update": {shownWithoutView{with(field.Number("stock"))},
			`Detail: column.Number("stock") is Editable, but the policy has no Update, so nobody could.`},
	} {
		if got := startupProblems(tt.resource, false); !strings.Contains(got, tt.want) {
			t.Errorf("%s: got %q", what, got)
		}
	}
}

// cellsOf writes a record's cells one to a line, in order of their names.
func cellsOf(cells map[string]screens.Cell) []string {
	var out []string
	for name, c := range cells {
		line := name + "=-"
		if c.Value != nil {
			line = name + "=" + *c.Value
		}
		for _, more := range []string{c.Label, c.Tone, c.Currency} {
			if more != "" {
				line += " " + more
			}
		}
		out = append(out, line)
	}
	slices.Sort(out)

	return out
}

func wholePage() layout.Node {
	return layout.Stack(
		layout.Section("Product", layout.Grid(2,
			column.Text("name"),
			column.Badge("status").Labels(map[any]string{testapp.Live: "On sale"}).Tones(map[any]column.Tone{testapp.Live: column.Positive}),
			column.Money("price"),
			column.Text("category.name").Label("Category"),
			column.Text("description"),
			column.Number("stock").Display(func(_ context.Context, v any) string { return fmt.Sprintf("%v left", v) }),
		)),
		layout.Side(column.Boolean("active"), column.Date("released_on")),
	)
}

func TestADetailShowsARecord(t *testing.T) {
	t.Parallel()

	r := shown{products: allOfProduct(), page: wholePage()}
	w := serveWrites(t, []resource.Resource{r, resource.Of[testapp.Category]()})

	var names []string
	for _, c := range w.screen.Detail.Columns {
		names = append(names, c.Name)
	}
	want := []string{"name", "status", "price", "category.name", "description", "stock", "active", "released_on"}
	if !slices.Equal(names, want) {
		t.Fatalf("got %q", names)
	}
	if root := w.screen.Detail.Root; root.Kind != "stack" || len(root.Children) != 2 || root.Children[1].Kind != "side" {
		t.Errorf("got %+v", root)
	}

	category := &testapp.Category{TeamID: 1, Name: "Kitchen"}
	stored(t, w.form, category)
	product := kept("p")
	product.Stock, product.CategoryID = 3, &category.ID
	key := stored(t, w.form, product)

	got := cellsOf(w.record(t, key).Cells)
	want = []string{
		"active=true", "category.name=Kitchen", "description=-", "name=p", "price=100 EUR", "released_on=-",
		"status=live On sale positive", "stock=3 left",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// A list cuts long text. The page it is read on shows all of it.
func TestADetailShowsALongTextWhole(t *testing.T) {
	t.Parallel()

	r := shown{products: allOfProduct(), page: page(
		// Longer than the column can hold, as only Display makes it.
		column.Text("name").Display(func(_ context.Context, v any) string { return strings.Repeat(fmt.Sprint(v), 400) }),
		column.Text("description"),
	).page}
	w := serveWrites(t, []resource.Resource{r, resource.Of[testapp.Category]()})

	long := strings.Repeat("é", 900)
	product := kept("n")
	product.Description = &long
	key := stored(t, w.form, product)

	got := cellsOf(w.record(t, key).Cells)
	want := []string{"description=" + long, "name=" + strings.Repeat("n", 400)}
	if !slices.Equal(got, want) {
		t.Errorf("got %d cells of %d and %d bytes", len(got), len(got[0]), len(got[len(got)-1]))
	}
}

func TestADetailNeverShowsASecret(t *testing.T) {
	t.Parallel()

	want := `Detail: "api_token" holds a secret, so the panel never shows it.`
	if got := startupProblems(page(column.Text("api_token")), true); !strings.Contains(got, want) {
		t.Errorf("got %q", got)
	}

	w := serveWrites(t, []resource.Resource{shown{products: allOfProduct(), page: wholePage()}, resource.Of[testapp.Category]()})
	token := "token-that-must-stay"
	product := kept("p")
	product.APIToken, product.CostNote = &token, "cost-that-must-stay"
	key := stored(t, w.form, product)

	res := w.client.GetJSON("/w/" + key)
	if res.Status != http.StatusOK || strings.Contains(res.Body, "must-stay") {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

func TestADetailOfARecordOutsideTheScope(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{
		shownActive{shown{products: allOfProduct(), page: column.Text("name")}}, resource.Of[testapp.Category](),
	})
	hidden := kept("hidden-product")
	hidden.Active = false
	key := stored(t, w.form, hidden)

	if res := w.client.GetJSON("/w/" + key); res.Status != http.StatusNotFound || strings.Contains(res.Body, "hidden-product") {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

func TestADetailHidesARelatedRecordTheUserMayNotSee(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{
		shown{products: allOfProduct(), page: column.Text("category.name")}, teamCategories{},
	})
	theirs := &testapp.Category{TeamID: 2, Name: "theirs-alone"}
	stored(t, w.form, theirs)
	product := kept("p")
	product.CategoryID = &theirs.ID
	key := stored(t, w.form, product)

	res := w.client.GetJSON("/w/" + key)
	record := decode[screens.Record](t, res)
	if res.Status != http.StatusOK || record.Cells["category.name"].Value != nil || strings.Contains(res.Body, "theirs-alone") {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

func TestEveryFieldKindCanBeEditedFromADetail(t *testing.T) {
	t.Parallel()

	products := serveWrites(t, []resource.Resource{
		page(
			column.Text("name").Editable(), column.Text("description").Editable(), column.Badge("status").Editable(),
			column.Money("price").Editable(), column.Text("category.name").Editable(), column.Decimal("weight").Editable(),
			column.Number("stock").Editable(), column.Boolean("active").Editable(), column.Date("released_on").Editable(),
		),
		resource.Of[testapp.Category](),
	})
	meetings := serveWrites(t, []resource.Resource{
		shownMeetings{meetings: everyKind(), page: column.DateTime("starts_at").Editable()},
	})
	users := serveWrites(t, []resource.Resource{shownUsers{}})

	var edits []string
	for _, c := range products.screen.Detail.Columns {
		edits = append(edits, c.Edits)
	}
	want := []string{"name", "description", "status", "price", "category", "weight", "stock", "active", "released_on"}
	if !slices.Equal(edits, want) {
		t.Fatalf("got %q", edits)
	}

	category := &testapp.Category{TeamID: 1, Name: "Kitchen"}
	stored(t, products.form, category)
	product := stored(t, products.form, kept("p"))
	meeting := stored(t, meetings.form, &testapp.Meeting{Name: "m"})
	user := stored(t, users.form, &testapp.User{Name: "Bo", Email: "bo@example.com", Password: "x"})

	for _, tt := range []struct {
		on     writes
		key    string
		field  string
		values map[string]any
		cell   string
		want   string
	}{
		{products, product, "name", map[string]any{"name": "q"}, "name", "name=q"},
		{products, product, "description", map[string]any{"description": "two\nlines"}, "description", "description=two\nlines"},
		{products, product, "status", map[string]any{"status": "draft"}, "status", "status=draft Draft"},
		{products, product, "price", map[string]any{"price": "2.50", "price_currency": "EUR"}, "price", "price=250 EUR"},
		{products, product, "category", map[string]any{"category": strconv.FormatInt(category.ID, 10)}, "category.name", "category.name=Kitchen"},
		{products, product, "weight", map[string]any{"weight": "1.125"}, "weight", "weight=1.125"},
		{products, product, "stock", map[string]any{"stock": "7"}, "stock", "stock=7"},
		{products, product, "active", map[string]any{"active": "false"}, "active", "active=false"},
		{products, product, "released_on", map[string]any{"released_on": "2026-02-03"}, "released_on", "released_on=2026-02-03"},
		{meetings, meeting, "starts_at", map[string]any{"starts_at": "2026-03-04T05:06:07Z"}, "starts_at", "starts_at=2026-03-04T05:06:07Z"},
		{users, user, "email", map[string]any{"email": "new@example.com"}, "email", "email=new@example.com"},
	} {
		res := tt.on.client.PatchJSON("/w/"+tt.key, tt.on.change(t, tt.key, tt.field, tt.values))
		if res.Status != http.StatusOK {
			t.Errorf("%s: got %d %s", tt.field, res.Status, res.Body)

			continue
		}
		cell := decode[screens.Record](t, res).Cells[tt.cell]
		if got := cellsOf(map[string]screens.Cell{tt.cell: cell}); got[0] != tt.want {
			t.Errorf("%s: got %q", tt.field, got[0])
		}
	}
}

func TestWithoutADetailARecordHasNoCells(t *testing.T) {
	t.Parallel()

	w, _, key := serveEdits(t, editable())

	if w.screen.Detail != nil || len(w.record(t, key).Cells) != 0 {
		t.Errorf("got %+v", w.record(t, key))
	}
}

func TestAnActionMayLeadToTheForm(t *testing.T) {
	t.Parallel()

	var to atomic.Value
	send := counting(&atomic.Int64{}, "send", func(context.Context, *testapp.Product, action.Input) (action.Result, error) {
		return action.Result{Message: "Sent.", To: to.Load().(string)}, nil
	})
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{send}}})
	key := stored(t, s.form, kept("p"))

	to.Store("products/12/edit")
	expect(t, s, "send", key, nil, http.StatusOK, `"To":"products/12/edit"`)

	for _, refused := range []string{"products/12/delete", "products//edit", "products/../edit", "nowhere/12/edit", "products/12/edit/x"} {
		to.Store(refused)
		if status, body := s.run("send", key, nil); status != http.StatusInternalServerError {
			t.Errorf("%q: got %d %s", refused, status, body)
		}
	}
}
