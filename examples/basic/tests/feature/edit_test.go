package feature_test

import (
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/tests"
)

type columns struct {
	Columns []struct {
		Name  string `json:"name"`
		Edits string `json:"edits"`
	} `json:"columns"`
}

// What the sample's lists let staff change in place.
func TestValuesAreChangedInPlace(t *testing.T) {
	t.Parallel()

	for resource, want := range map[string]string{"products": "name,status,stock", "suppliers": "active"} {
		var edits []string
		for _, c := range answer[columns](t, as(t, "admin@example.com"), "/resources/"+resource).Columns {
			if c.Edits != "" {
				edits = append(edits, c.Edits)
			}
		}
		if got := strings.Join(edits, ","); got != want {
			t.Errorf("%s: got %q, want %q", resource, got, want)
		}
	}

	client := tests.New(t, nil)
	admin := tests.As(t, client, "admin@example.com")
	products := tests.As(t, client, "support@example.com").Resource("products")

	products.Edit(1, "stock", wheelhousetest.Values{"stock": 12}).AssertOK()
	products.Edit(1, "status", wheelhousetest.Values{"status": "archived"}).AssertOK()
	client.AssertDatabaseHas("products", map[string]any{"id": 1, "stock": 12, "status": "archived"})

	suppliers := admin.Resource("suppliers")
	suppliers.Create(wheelhousetest.Values{
		"name": "Oakworks", "contact_email": "hello@example.com", "country": "SE", "active": true,
	}).AssertCreated()
	tests.As(t, client, "support@example.com").Resource("suppliers").
		Edit(1, "active", wheelhousetest.Values{"active": false}).AssertForbidden()
	suppliers.Edit(1, "active", wheelhousetest.Values{"active": false}).AssertOK()
	client.AssertDatabaseHas("suppliers", map[string]any{"id": 1, "active": false})
}
