package screens_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// put saves a record with changes on top of what was read, and wants status.
func (w writes) put(t *testing.T, what, key string, changes map[string]any, status int, message string) {
	t.Helper()

	res := w.client.PutJSON("/w/"+key, w.edited(t, key, changes))
	if res.Status != status || !strings.Contains(res.Body, message) {
		t.Errorf("%s: got %d %s, want %d %q", what, res.Status, res.Body, status, message)
	}
}

func fees() meetings {
	return meetings{form: layout.Stack(field.Text("name"), field.Money("fee").Currency("EUR", "USD"))}
}

// A currency the record already has is checked like any other, however it is
// written.
func TestMoneyIsCheckedInAnyStoredCurrency(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{fees()})
	meeting := &testapp.Meeting{Name: "m", Fee: testapp.Fee{Amount: 100, Currency: "usd"}}
	key := stored(t, w.form, meeting)

	for amount, message := range map[string]string{
		"99999999999999999999": "out of range",
		"400":                  "out of range",
		"-400":                 "out of range",
		"1.23456789":           "decimal places",
	} {
		w.put(t, amount, key, map[string]any{"fee": amount}, http.StatusUnprocessableEntity, message)
	}
	if got := found[testapp.Meeting](t, w, meeting.ID).Fee; got != meeting.Fee {
		t.Errorf("got %+v", got)
	}
}

func TestARecordWithoutACurrencyStillSaves(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{offers{}})
	amount := int64(500)
	free := &testapp.Offer{Name: "free"}
	priced := &testapp.Offer{Name: "priced", Price: testapp.Price{Amount: &amount, Currency: "EUR"}}
	first, second := stored(t, w.form, free), stored(t, w.form, priced)

	w.put(t, "renaming one without a price", first, map[string]any{"name": "still free"}, http.StatusOK, "still free")
	w.put(t, "clearing a price", second, map[string]any{"price": nil, "price_currency": nil}, http.StatusOK, "priced")

	if got := found[testapp.Offer](t, w, priced.ID).Price; got.Amount != nil || got.Currency != "" {
		t.Errorf("cleared: got %+v", got)
	}
}

type offers struct{ resource.Base[testapp.Offer] }

func (offers) Form() layout.Node {
	return layout.Stack(field.Text("name"), field.Money("price").Currency("EUR"))
}

// What a record already holds may break the form's rules. It only has to pass
// them once it is changed.
func TestUntouchedValuesAreNotCheckedAgain(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{inForm(
		field.Text("name").Required().Max(5), field.Select("status").Required(),
		field.Money("price").Currency("EUR"), field.Number("stock"),
		field.Textarea("description").Min(10),
	)})
	short := "short"
	product := &testapp.Product{Name: "far too long a name", Description: &short, Active: true}
	key := stored(t, w.form, product)

	w.put(t, "another field", key, map[string]any{"stock": "3"}, http.StatusOK, "")

	after := found[testapp.Product](t, w, product.ID)
	if after.Stock != 3 || after.Name != product.Name || after.Status != "" || after.Price != product.Price {
		t.Errorf("got %+v", after)
	}
	w.put(t, "a changed name", key, map[string]any{"name": "also too long"}, http.StatusUnprocessableEntity, "must not be greater than 5")
	w.put(t, "a changed currency", key, map[string]any{"price_currency": "GBP"}, http.StatusUnprocessableEntity, "price currency is invalid")
}

type never struct{}

func (never) Validate(context.Context, validation.Field) error {
	return &validation.Failure{Message: "No."}
}

// Skipping unchanged values never skips what another change brings into play.
func TestWhatAChangeBringsIntoPlayIsStillChecked(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{inForm(
		field.Text("name"), field.Select("status"),
		field.Textarea("description").Required().VisibleWhen(cond.Eq("status", testapp.Live)),
		field.Number("stock"),
	)})
	key := stored(t, w.form, &testapp.Product{Name: "p", Status: testapp.Draft})
	own := serveWrites(t, []resource.Resource{inForm(field.Text("name"), field.Number("stock").Rules(never{}))})
	other := stored(t, own.form, &testapp.Product{Name: "q"})

	w.put(t, "a field that appears", key, map[string]any{"status": "live"}, http.StatusUnprocessableEntity, "description field is required")
	own.put(t, "the application's own rule", other, map[string]any{"name": "r"}, http.StatusUnprocessableEntity, "No.")
}

// The record is gone from the writer's page once someone else changed it, not
// refused for what the writer didn't touch.
func TestASaveOfAChangedRecordIsAConflictEvenWithAnOldValue(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{linkedProducts(), teamCategories{}})
	mine, theirs := testapp.Category{TeamID: 1, Name: "mine"}, testapp.Category{TeamID: 2, Name: "theirs"}
	categories(t, w, &mine, &theirs)
	product := kept("p")
	product.CategoryID = &theirs.ID
	key := stored(t, w.form, product)
	body := w.edited(t, key, map[string]any{"name": "renamed"})
	if _, err := db.Table("products").WhereEq("id", product.ID).Update(w.client.Context(), db.Values{"category_id": mine.ID}); err != nil {
		t.Fatal(err)
	}

	res := w.client.PutJSON("/w/"+key, body)

	if res.Status != http.StatusConflict {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
	live := w.client.WithPrecognition().PutJSON("/w/"+key, w.edited(t, key, map[string]any{"_version": body["_version"]}))
	if live.Status != http.StatusNoContent {
		t.Errorf("a live check: got %d %s", live.Status, live.Body)
	}
}

type ownRecords struct{ products }

func (ownRecords) Policy() policy.Policy {
	always := func(context.Context, *testapp.User) error { return nil }
	allow := func(*testapp.Product) auth.Ability[testapp.User] { return always }

	return policy.For[testapp.User, testapp.Product]{
		ViewAny: func() auth.Ability[testapp.User] { return always },
		View: func(p *testapp.Product) auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Allow(p.Name != "gone") }
		},
		Update:     allow,
		AllRecords: true,
	}
}

func TestASaveThatWouldHideTheRecordIsRolledBack(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{ownRecords{inForm(field.Text("name"))}})
	product := kept("p")
	key := stored(t, w.form, product)

	w.put(t, "a save that hides", key, map[string]any{"name": "gone"}, http.StatusForbidden, "would leave what you may see")

	if got := found[testapp.Product](t, w, product.ID); got.Name != "p" {
		t.Errorf("got %q", got.Name)
	}
}

func TestAPickerFindsARecordByItsKey(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{resource.Of[testapp.Shipment](), resource.Of[testapp.Order]()})
	var last testapp.Order
	for range 25 {
		last = testapp.Order{Total: 1}
		if err := model.Create(w.client.Context(), &last); err != nil {
			t.Fatal(err)
		}
	}

	type answer struct {
		Options []struct{ Value string }
		More    bool
	}
	got := decode[answer](t, w.client.GetJSON("/o/order?search="+strconvKey(last.ID)))

	if len(got.Options) != 1 || got.Options[0].Value != strconvKey(last.ID) || got.More {
		t.Errorf("got %+v", got)
	}
	for _, search := range []string{"nothing", "99999999999999999999"} {
		if none := decode[answer](t, w.client.GetJSON("/o/order?search="+search)); len(none.Options) != 0 {
			t.Errorf("%s: got %+v", search, none)
		}
	}
	if all := decode[answer](t, w.client.GetJSON("/o/order")); len(all.Options) != 20 || !all.More {
		t.Errorf("without a search: got %+v", all)
	}
}
