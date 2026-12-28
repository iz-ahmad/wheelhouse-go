package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/models"
	"app/tests"
)

// Seeded: product 1 is live and sold out, 4 is a draft, and both are in stock
// of different categories.
const soldOut, draft = 1, 4

func product(t *testing.T, client *laraveltest.Client, id int64) models.Product {
	t.Helper()

	found, err := model.Query[models.Product]().Find(client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func products(t *testing.T, client *laraveltest.Client, who string) *wheelhousetest.Resource {
	t.Helper()

	return tests.As(t, client, who+"@example.com").Resource("products")
}

func TestWhatAProductOffers(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)

	products(t, client, "admin").AssertActions(draft, "publish", "move", "restock", "archive")
	products(t, client, "support").AssertActions(draft, "publish", "move", "restock")
	products(t, client, "support").AssertActions(soldOut, "move", "restock")
}

func TestPublishingDrafts(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	support := products(t, client, "support")

	support.ActOn("publish", []any{draft, soldOut}, nil).AssertDone(1).AssertSkipped(1)
	if got := product(t, client, draft); *got.Status != models.Live {
		t.Errorf("got %s", *got.Status)
	}
	support.Tab("drafts").ActOnAll("publish", nil).AssertSkipped(0)
	support.Tab("drafts").AssertDoesNotSee(draft)
	if got := support.Tab("drafts").Keys(); len(got) != 0 {
		t.Errorf("still drafts: %v", got)
	}
}

func TestOnlyAdminsArchive(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)

	products(t, client, "support").Act("archive", draft, nil).AssertForbidden()
	products(t, client, "support").Start("archive-sold-out", nil).AssertForbidden()
	products(t, client, "admin").Act("archive", draft, nil).AssertOK()
	products(t, client, "admin").Act("archive", draft, nil).AssertUnprocessable()
	if got := product(t, client, draft); *got.Status != models.Archived {
		t.Errorf("got %s", *got.Status)
	}
}

func TestMovingAndRestocking(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	support := products(t, client, "support")

	support.ActOn("move", []any{1, 2, 3}, wheelhousetest.Values{"category": 8}).AssertDone(3)
	if got := product(t, client, 2); *got.CategoryID != 8 {
		t.Errorf("category %d", *got.CategoryID)
	}
	support.Act("move", 1, wheelhousetest.Values{"category": 999}).AssertInvalid("category")

	before := *product(t, client, draft).Stock
	support.Act("restock", draft, wheelhousetest.Values{"quantity": 5}).AssertOK()
	if got := product(t, client, draft); *got.Stock != before+5 || got.RestockedAt == nil {
		t.Errorf("stock %d, was %d", *got.Stock, before)
	}
	support.Act("restock", draft, wheelhousetest.Values{"quantity": 0}).AssertInvalid("quantity")
}

func TestArchivingWhatIsSoldOut(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)

	res := products(t, client, "admin").Start("archive-sold-out", nil)
	res.AssertOK()
	res.AssertSee("1 sold-out product archived.")
	if got := product(t, client, soldOut); *got.Status != models.Archived {
		t.Errorf("got %s", *got.Status)
	}
}
