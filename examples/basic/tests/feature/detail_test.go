package feature_test

import (
	"net/http"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/tests"
)

// A product is read on its own page, and changed there one value at a time.
func TestAProductHasAPageToReadItOn(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	products := tests.As(t, client, "admin@example.com").Resource("products")

	products.AssertShows(4, "name", "Jute rug").
		AssertShows(4, "category.name", "Living room").
		AssertShows(4, "price", "26.61 EUR").
		AssertShows(4, "status", "Draft")

	products.Edit(4, "price", wheelhousetest.Values{"price": "30.00", "price_currency": "USD"}).AssertOK()
	products.Edit(4, "category", wheelhousetest.Values{"category": "1"}).AssertOK()
	products.Edit(4, "description", wheelhousetest.Values{"description": "Flat woven."}).AssertOK()
	products.AssertShows(4, "price", "30.00 USD").
		AssertShows(4, "category.name", "Kitchen").
		AssertShows(4, "description", "Flat woven.")

	// Suppliers have none, and open on their form.
	if status := as(t, "admin@example.com").GetJSON("/admin/api/v1/resources/suppliers/detail").Status; status != http.StatusNotFound {
		t.Errorf("suppliers have a page to read on: status %d", status)
	}
}
