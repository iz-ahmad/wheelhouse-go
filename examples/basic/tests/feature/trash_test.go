package feature_test

import (
	"testing"

	"app/tests"
)

func TestADeletedProductWaitsInTheTrash(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	support := tests.As(t, client, "support@example.com").Resource("products")
	admin := tests.As(t, client, "admin@example.com").Resource("products")

	support.Delete(4).AssertNoContent()
	support.AssertTrashed(4).AssertDoesNotSee(4)
	support.ForceDelete(4).AssertForbidden()
	support.Restore(4).AssertNoContent()
	support.AssertSees(4)

	support.Delete(4).AssertNoContent()
	admin.ForceDelete(4).AssertNoContent()
	client.AssertDatabaseMissing("products", map[string]any{"id": 4})
}

// An action's own query reads the trash unless it says otherwise.
func TestArchivingWhatIsSoldOutLeavesTheTrash(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	admin := tests.As(t, client, "admin@example.com").Resource("products")
	admin.Delete(soldOut).AssertNoContent()

	admin.Start("archive-sold-out", nil).AssertOK()

	client.AssertDatabaseHas("products", map[string]any{"id": soldOut, "status": "live"})
}
