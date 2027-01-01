package wheelhousetest_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

// The code of docs/testing.md, so that it compiles.

func ExampleAs() {
	_ = func(t *testing.T, client *laraveltest.Client, admin, support, member testapp.User, mine, theirs testapp.Tag) {
		wheelhousetest.As(t, client, &admin).
			AssertOpen().
			AssertMenu("products", "categories")
		wheelhousetest.As(t, client, &member).AssertClosed()
		wheelhousetest.AsGuest(t, client).AssertClosed()

		products := wheelhousetest.As(t, client, &support).Resource("products")
		products.AssertSees(mine.ID).AssertDoesNotSee(theirs.ID)
		products.Create(wheelhousetest.Values{"name": "Lamp", "price": "49.90"}).AssertCreated()
		products.Create(wheelhousetest.Values{"name": ""}).AssertInvalid("name")
		products.Update(mine.ID, wheelhousetest.Values{"status": "live"}).AssertOK()
		products.Delete(mine.ID).AssertForbidden()
		products.Edit(mine.ID, "stock", wheelhousetest.Values{"stock": 12}).AssertOK()
		products.AssertShows(mine.ID, "price", "49.90 EUR")
		products.Filter("status", "live").AssertTotal("price", "sum", "49.90 EUR")
		products.Tab("live").Filter("stock", "..5").AssertSees(mine.ID).AssertDoesNotSee(theirs.ID)
		products.Where(`{"any": [["stock", "between", "..5"], ["name", "starts", "Desk"]]}`).AssertSees(mine.ID)

		wheelhousetest.As(t, client, &support).Resource("users").AssertClosed()
		wheelhousetest.As(t, client, &support).Search("lamp").
			AssertHas("products", "Desk lamp").
			AssertLacks("products", "Their lamp")
	}
}

func ExampleResource_Act() {
	_ = func(t *testing.T, client *laraveltest.Client, support testapp.User, draft, live testapp.Product) {
		products := wheelhousetest.As(t, client, &support).Resource("products")

		products.AssertActions(draft.ID, "publish", "restock")
		products.Act("restock", draft.ID, wheelhousetest.Values{"quantity": 3}).AssertOK()
		products.Start("archive-sold-out", nil).AssertOK()

		products.ActOn("publish", []any{draft.ID, live.ID}, nil).AssertDone(1).AssertSkipped(1)
		products.Filter("status", "draft").ActOnAll("publish", nil).AssertDone(0)
	}
}

func ExampleResource_Export() {
	_ = func(t *testing.T, client *laraveltest.Client, support testapp.User) {
		products := wheelhousetest.As(t, client, &support).Resource("products")

		products.Filter("status", "live").Export().
			AssertRows([]string{"Desk lamp", "live", "49.90", "EUR"})
	}
}

func ExampleResource_Restore() {
	_ = func(t *testing.T, client *laraveltest.Client, support testapp.User, mine testapp.Product) {
		products := wheelhousetest.As(t, client, &support).Resource("products")

		products.Delete(mine.ID).AssertNoContent()
		products.AssertTrashed(mine.ID).AssertDoesNotSee(mine.ID)
		products.ForceDelete(mine.ID).AssertForbidden()
		products.Restore(mine.ID).AssertNoContent()
		products.AssertSees(mine.ID)
	}
}
