package screens_test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type editing struct {
	products
	table []column.Column
}

func (e editing) Table() []column.Column { return e.table }

type editingWithoutUpdate struct{ editing }

func (editingWithoutUpdate) Policy() policy.Policy {
	yes := func(context.Context, *testapp.User) error { return nil }

	return policy.For[testapp.User, testapp.Product]{
		AllRecords: true,
		ViewAny:    func() auth.Ability[testapp.User] { return yes },
		View:       func(*testapp.Product) auth.Ability[testapp.User] { return yes },
	}
}

func startupProblems(r resource.Resource, allowAll bool) string {
	var found problems.List
	screens.Build([]resource.Resource{r, resource.Of[testapp.Category]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: allowAll}, &found)
	if err := found.Err(); err != nil {
		return err.Error()
	}

	return ""
}

func TestEveryMistakeWithEditableSaysHowToFixIt(t *testing.T) {
	t.Parallel()

	one := func(c column.Column, fields ...field.Field) editing {
		nodes := []layout.Node{field.Text("name")}
		for _, f := range fields {
			nodes = append(nodes, f)
		}

		return editing{products: inForm(nodes...), table: []column.Column{column.Text("name"), c}}
	}
	stock := column.Number("stock").Editable()

	for what, tt := range map[string]struct {
		resource editing
		want     []string
	}{
		"no field": {one(stock), []string{
			`Table: column.Number("stock") is Editable, but the form has no field for it.`,
			`Add field.Number("stock") to Form, or remove Editable.`,
		}},
		"read only": {one(stock, field.Number("stock").ReadOnly()), []string{
			`Table: column.Number("stock") is Editable, but its field is ReadOnly.`,
		}},
		"only on create": {one(stock, field.Number("stock").OnlyOnCreate()), []string{
			`Table: column.Number("stock") is Editable, but its field is OnlyOnCreate.`,
		}},
		"a date": {one(column.Date("released_on").Editable(), field.Date("released_on")), []string{
			`Table: column.Date("released_on") is Editable, but a list can't edit a date.`, "Remove Editable.",
		}},
		"long text": {one(column.Text("description").Editable(), field.Textarea("description")), []string{
			`but a list can't edit a textarea.`,
		}},
		"money": {one(column.Money("price").Editable(), field.Money("price").Currency("EUR")), []string{
			`but a list can't edit money.`,
		}},
		"a relationship": {one(column.Text("category.name").Editable(), field.BelongsTo("category")), []string{
			`Table: column.Text("category.name") is Editable, but a list can't edit a relationship.`, "Remove Editable.",
		}},
	} {
		got := startupProblems(tt.resource, true)
		for _, want := range tt.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: got %q, want %q", what, got, want)
			}
		}
	}

	got := startupProblems(editingWithoutUpdate{one(stock, field.Number("stock"))}, false)
	want := `Table: column.Number("stock") is Editable, but the policy has no Update, so nobody could.`
	if !strings.Contains(got, want) {
		t.Errorf("no update: got %q", got)
	}
}

func TestAnEditableColumnNamesItsField(t *testing.T) {
	t.Parallel()

	r := editing{table: []column.Column{
		column.Text("name").Editable(), column.Badge("status").Editable(), column.Number("stock").Editable(),
		column.Boolean("active").Editable(), column.Decimal("weight").Editable(), column.Text("description"),
	}}
	r.products = inForm(field.Text("name"), field.Select("status"), field.Number("stock"),
		field.Toggle("active"), field.Decimal("weight"), field.Text("description"))

	var got []string
	for _, c := range build(t, r)[0].Columns {
		got = append(got, c.Edits)
	}
	if want := []string{"name", "status", "stock", "active", "weight", ""}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// draftsHaveNoStock is an application's rule that reads another field.
type draftsHaveNoStock struct{}

func (draftsHaveNoStock) Validate(_ context.Context, f validation.Field) error {
	if f.Other("status").String() == "draft" && fmt.Sprint(f.Value) != "0" {
		return &validation.Failure{Message: "Drafts have no stock."}
	}

	return nil
}

func editable(rules ...validation.Rule) shelfProducts {
	return shelfProducts{products: inForm(
		field.Text("name").Required().Max(8).Unique(),
		field.Select("status"),
		field.Money("price").Currency("EUR", "JPY"),
		field.Number("stock").Rules(append([]validation.Rule{draftsHaveNoStock{}}, rules...)...),
		field.Toggle("active"),
		field.Date("released_on").Required().VisibleWhen(cond.Eq("status", testapp.Draft)),
		field.Textarea("description").ReadOnly(),
	)}
}

func serveEdits(t *testing.T, r resource.Resource) (writes, *testapp.Product, string) {
	t.Helper()

	w := serveWrites(t, []resource.Resource{r})
	product := kept("p")
	product.Stock = 1

	return w, product, stored(t, w.form, product)
}

// change is an edit of a field, made from what the record shows now.
func (w writes) change(t *testing.T, key, name string, values map[string]any) map[string]any {
	t.Helper()

	record := w.record(t, key)
	was := map[string]any{}
	for input := range values {
		was[input] = record.Values[input].Value
	}

	return map[string]any{"field": name, "values": values, "was": was}
}

func (w writes) edit(t *testing.T, key, name, value string) *webtest.Response {
	t.Helper()

	return w.client.PatchJSON("/w/"+key, w.change(t, key, name, map[string]any{name: value}))
}

func TestAnEditChangesOnlyItsField(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	// What the record holds need not pass today's rules to be left alone.
	if err := model.Update(w.client.Context(), product, db.Values{"name": "much too long", "cost_note": "kept"}); err != nil {
		t.Fatal(err)
	}
	before := w.record(t, key)

	res := w.edit(t, key, "stock", "5")
	saved := decode[screens.Record](t, res)
	if res.Status != http.StatusOK || *saved.Values["stock"].Value != "5" || saved.Version == before.Version {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	got := found[testapp.Product](t, w, product.ID)
	if got.Stock != 5 || got.Name != "much too long" || got.CostNote != "kept" || got.Price != product.Price || !got.Active {
		t.Errorf("got %+v", got)
	}
}

func TestAnEditRunsTheFormsRules(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	stored(t, w.form, kept("taken"))

	const refused = http.StatusUnprocessableEntity
	refusedWith(t, "required", w.edit(t, key, "name", ""), refused, "The name field is required.")
	refusedWith(t, "max", w.edit(t, key, "name", "much too long"), refused, "The name field must not be greater than 8 characters.")
	refusedWith(t, "unique", w.edit(t, key, "name", "taken"), refused, "The name has already been taken.")

	if err := model.Update(w.client.Context(), product, db.Values{"status": testapp.Draft, "released_on": "2026-01-02", "stock": 0}); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, "another field", w.edit(t, key, "stock", "4"), refused, "Drafts have no stock.")

	if got := found[testapp.Product](t, w, product.ID); got.Name != "p" || got.Stock != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAnEditRunsTheUpdateHook(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{gadgets{}})
	gadget := &testapp.Gadget{Name: "g"}
	key := stored(t, w.form, gadget)

	if res := w.edit(t, key, "name", "renamed"); res.Status != http.StatusOK {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	if got := found[testapp.Gadget](t, w, gadget.ID); got.Name != "renamed" || got.Trail != "creating updating" {
		t.Errorf("got %+v", got)
	}

	locked := stored(t, w.form, &testapp.Gadget{Name: "locked"})
	refusedWith(t, "a hook's refusal", w.edit(t, locked, "name", "other"), 423, "This one is locked.")
}

func TestAnEditOfAStaleFieldIsRefused(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	body := w.change(t, key, "stock", map[string]any{"stock": "9"})
	if err := model.Update(w.client.Context(), product, db.Values{"stock": 3}); err != nil {
		t.Fatal(err)
	}

	res := w.client.PatchJSON("/w/"+key, body)
	moved := decode[screens.Moved](t, res)
	if res.Status != http.StatusConflict || len(moved.Values) != 1 || *moved.Values["stock"].Value != "3" {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
	if got := found[testapp.Product](t, w, product.ID); got.Stock != 3 {
		t.Errorf("it was overwritten: %+v", got)
	}
}

// An answer lost on the way is asked for again, with what was seen before it.
func TestAnEditSentAgainAfterItWasSavedSucceeds(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	body := w.change(t, key, "stock", map[string]any{"stock": "9"})
	w.client.PatchJSON("/w/"+key, body).AssertOK()
	saved := found[testapp.Product](t, w, product.ID)

	res := w.client.PatchJSON("/w/"+key, body)

	if got := found[testapp.Product](t, w, product.ID); res.Status != http.StatusOK || got.Stock != 9 || !got.UpdatedAt.Equal(saved.UpdatedAt) {
		t.Errorf("got %d %s: %+v", res.Status, res.Body, got)
	}
}

func TestAnEditBesideAnotherFieldsChangeSucceeds(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	body := w.change(t, key, "stock", map[string]any{"stock": "9"})
	if err := model.Update(w.client.Context(), product, db.Values{"name": "theirs"}); err != nil {
		t.Fatal(err)
	}

	res := w.client.PatchJSON("/w/"+key, body)
	if got := found[testapp.Product](t, w, product.ID); res.Status != http.StatusOK || got.Stock != 9 || got.Name != "theirs" {
		t.Errorf("got %d %s: %+v", res.Status, res.Body, got)
	}
}

// meanwhileAlways changes the record each time the edit is checked.
type meanwhileAlways struct {
	mu     sync.Mutex
	change func(context.Context, int) error
	times  int
}

func (m *meanwhileAlways) Validate(ctx context.Context, _ validation.Field) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.times++

	return m.change(ctx, m.times)
}

func TestAChangeWhileAnEditIsSavedIsNotLost(t *testing.T) {
	t.Parallel()

	for what, tt := range map[string]struct {
		column string
		every  bool
		status int
		stock  int64
	}{
		"another field, once":      {column: "name", status: http.StatusOK, stock: 9},
		"the same field":           {column: "stock", status: http.StatusConflict, stock: 101},
		"another field, each time": {column: "name", every: true, status: http.StatusConflict, stock: 1},
	} {
		t.Run(what, func(t *testing.T) {
			var w writes
			var product *testapp.Product
			change := &meanwhileAlways{}
			change.change = func(ctx context.Context, n int) error {
				if n > 1 && !tt.every {
					return nil
				}
				var value any = fmt.Sprintf("new %d", n)
				if tt.column == "stock" {
					value = 100 + n
				}
				_, err := db.Table("products").WhereEq("id", product.ID).Update(ctx, db.Values{tt.column: value})

				return err
			}
			w, product, key := serveEdits(t, editable(change))

			res := w.edit(t, key, "stock", "9")
			got := found[testapp.Product](t, w, product.ID)
			if res.Status != tt.status || got.Stock != tt.stock {
				t.Errorf("got %d %s, stock %d", res.Status, res.Body, got.Stock)
			}
		})
	}
}

func TestTwoEditsAtOnceKeepOne(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	bodies := []map[string]any{
		w.change(t, key, "stock", map[string]any{"stock": "7"}),
		w.change(t, key, "stock", map[string]any{"stock": "8"}),
	}

	statuses := make([]int, len(bodies))
	var wg sync.WaitGroup
	for i, body := range bodies {
		wg.Go(func() { statuses[i] = w.client.PatchJSON("/w/"+key, body).Status })
	}
	wg.Wait()

	got := found[testapp.Product](t, w, product.ID)
	want := int64(7)
	if statuses[1] == http.StatusOK {
		want = 8
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusOK, http.StatusConflict}) || got.Stock != want {
		t.Errorf("got %v, stock %d", statuses, got.Stock)
	}
}

func TestAnEditOutsideTheScopeIsNotFound(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{editable()})
	hidden := kept("hidden")
	hidden.Active = false
	key := stored(t, w.form, hidden)

	res := w.client.PatchJSON("/w/"+key, map[string]any{
		"field": "stock", "values": map[string]any{"stock": "9"}, "was": map[string]any{"stock": "0"},
	})
	if got := found[testapp.Product](t, w, hidden.ID); res.Status != http.StatusNotFound || got.Stock != 0 {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

func TestAnEditThatLeavesTheScopeIsUndone(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())

	res := w.edit(t, key, "active", "false")
	refusedWith(t, "leaving", res, http.StatusForbidden, "the record would leave what you may see.")
	if got := found[testapp.Product](t, w, product.ID); !got.Active {
		t.Errorf("got %+v", got)
	}
}

func TestAnEditNeedsUpdate(t *testing.T) {
	t.Parallel()

	r := editable()
	r.deny = "update"
	w, product, key := serveEdits(t, r)

	res := w.edit(t, key, "stock", "9")
	if got := found[testapp.Product](t, w, product.ID); res.Status != http.StatusForbidden || got.Stock != 1 {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

func TestAnEditOfAnUnknownReadOnlyOrHiddenField(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())

	for _, name := range []string{"nope", "cost_note", "description", "price_currency", ""} {
		res := w.client.PatchJSON("/w/"+key, map[string]any{
			"field": name, "values": map[string]any{name: "x"}, "was": map[string]any{name: ""},
		})
		if res.Status != http.StatusNotFound {
			t.Errorf("%q: got %d %s", name, res.Status, res.Body)
		}
	}
	res := w.edit(t, key, "released_on", "2026-01-02")
	refusedWith(t, "hidden", res, http.StatusUnprocessableEntity, "This field isn't used for this record.")

	got := found[testapp.Product](t, w, product.ID)
	if got.Description != nil || got.ReleasedOn != nil || got.CostNote != "" {
		t.Errorf("got %+v", got)
	}
}

func TestAnEditWithOtherInputsIsRefused(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	price := map[string]any{"price": "1.00", "price_currency": "EUR"}

	for what, body := range map[string]map[string]any{
		"one missing":     {"field": "price", "values": map[string]any{"price": "2"}, "was": price},
		"one missing was": {"field": "price", "values": price, "was": map[string]any{"price": "1.00"}},
		"one too many":    {"field": "stock", "values": map[string]any{"stock": "9", "name": "x"}, "was": map[string]any{"stock": "1"}},
		"a version":       {"field": "stock", "values": map[string]any{"stock": "9", "_version": "x"}, "was": map[string]any{"stock": "1"}},
		"another input":   {"field": "stock", "values": map[string]any{"name": "x"}, "was": map[string]any{"stock": "1"}},
		"nothing":         {"field": "stock"},
	} {
		refusedWith(t, what, w.client.PatchJSON("/w/"+key, body), http.StatusUnprocessableEntity, "Reload the page and try again.")
	}
	if got := found[testapp.Product](t, w, product.ID); got.Stock != 1 || got.Name != "p" || got.Price != product.Price {
		t.Errorf("got %+v", got)
	}
}

func TestAnEditThatBringsAFieldIntoViewChecksIt(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())

	res := w.edit(t, key, "status", "draft")
	refusedWith(t, "status", res, http.StatusUnprocessableEntity, `"released_on":["The released on field is required."]`)
	if got := found[testapp.Product](t, w, product.ID); got.Status != testapp.Live {
		t.Errorf("got %+v", got)
	}
}

func TestMoneyIsEditedWithItsCurrency(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())

	half := w.change(t, key, "price", map[string]any{"price": "1.5", "price_currency": "JPY"})
	refusedWith(t, "half a yen", w.client.PatchJSON("/w/"+key, half), http.StatusUnprocessableEntity, "price")

	res := w.client.PatchJSON("/w/"+key, w.change(t, key, "price", map[string]any{"price": "250", "price_currency": "JPY"}))
	got := found[testapp.Product](t, w, product.ID)
	if res.Status != http.StatusOK || got.Price != (testapp.Money{Amount: 250, Currency: "JPY"}) {
		t.Errorf("got %d %s: %+v", res.Status, res.Body, got.Price)
	}
}

func TestAnUnchangedEditWritesNothing(t *testing.T) {
	t.Parallel()

	w, product, key := serveEdits(t, editable())
	then := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if _, err := db.Table("products").WhereEq("id", product.ID).Update(w.client.Context(), db.Values{"updated_at": then}); err != nil {
		t.Fatal(err)
	}

	res := w.edit(t, key, "stock", "1")
	if got := found[testapp.Product](t, w, product.ID); res.Status != http.StatusOK || !got.UpdatedAt.Equal(then) {
		t.Errorf("got %d %s, updated %v", res.Status, res.Body, got.UpdatedAt)
	}
}
