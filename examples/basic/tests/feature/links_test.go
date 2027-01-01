package feature_test

import (
	"net/http"
	"slices"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/models"
	"app/tests"
)

func TestAProductsTagsAreSavedWithIt(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	support := products(t, client, "support")
	tagged := func(want ...int64) {
		t.Helper()
		found, err := model.Query[models.Product]().With("tags").Find(client.Context(), draft)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, tag := range found.Tags {
			got = append(got, tag.ID)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("tagged %v, want %v", got, want)
		}
	}

	support.Update(draft, wheelhousetest.Values{"tags": []int{1, 5}}).AssertOK()
	tagged(1, 5)
	support.Update(draft, wheelhousetest.Values{"tags": []int{}}).AssertOK()
	tagged()
}

func TestOnlyAnAdminMakesATag(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	values := wheelhousetest.Values{"name": "Limited"}

	tests.As(t, client, "support@example.com").Resource("tags").Create(values).AssertForbidden()
	tests.As(t, client, "admin@example.com").Resource("tags").Create(values).AssertCreated()
}

func TestASupplierKeepsAPriceForEachProduct(t *testing.T) {
	t.Parallel()

	admin := as(t, "admin@example.com")
	tests.As(t, admin, "admin@example.com").Resource("suppliers").
		Create(wheelhousetest.Values{"name": "Acme", "contact_email": "sales@acme.example", "country": "NL"}).AssertCreated()
	attach := "/admin/api/v1/resources/suppliers/records/1/relations/products/attach"

	admin.PostJSON(attach, map[string]any{"keys": []string{"1"}}).AssertStatus(http.StatusUnprocessableEntity)
	admin.PostJSON(attach, map[string]any{"keys": []string{"1"}, "values": map[string]string{"price": "12.50"}}).
		AssertStatus(http.StatusNoContent)
	linked := answer[records](t, admin, "/resources/products/records?via=suppliers/products/1")
	if linked.Total != 1 || *linked.Data[0].Cells["pivot.price"].Value != "12.5" {
		t.Errorf("got %+v", linked)
	}
}
