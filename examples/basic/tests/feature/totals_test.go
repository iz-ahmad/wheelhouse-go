package feature_test

import (
	"testing"

	"app/tests"
)

// The products' list adds up what it shows.
func TestTheProductListIsTotalled(t *testing.T) {
	t.Parallel()

	products := tests.As(t, tests.New(t, nil), "admin@example.com").Resource("products")

	// The sixteen things for the kitchen.
	products.Filter("category", "1").
		AssertTotal("stock", "sum", "1140").
		AssertTotal("price", "sum", "2107.20 EUR").
		AssertTotal("price", "avg", "131.70 EUR")
}
