package feature_test

import (
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/models"
	"app/tests"
)

type record struct {
	CanUpdate bool `json:"can_update"`
	CanDelete bool `json:"can_delete"`
}

type page struct {
	CanCreate bool `json:"can_create"`
}

// What each role may do with a record it was seeded with: read it, save it and
// delete it, and create another.
func TestWhatEachRoleMayDo(t *testing.T) {
	t.Parallel()

	type may struct{ view, create, update, remove bool }
	all, look, none := may{true, true, true, true}, may{view: true}, may{}

	for resource, want := range map[string]map[string]may{
		"products":   {"admin": all, "support": all},
		"categories": {"admin": all, "support": all},
		"customers":  {"admin": all, "support": {view: true, create: true, update: true}},
		"suppliers":  {"admin": all, "support": none},
		"users":      {"admin": {view: true, update: true, remove: true}, "support": look},
	} {
		for who, allowed := range want {
			t.Run(who+" "+resource, func(t *testing.T) {
				t.Parallel()

				client := tests.New(t, nil)
				panel := tests.As(t, client, who+"@example.com").Resource(resource)

				// No supplier is seeded, so that a list has nothing to show.
				if resource == "suppliers" && allowed.create {
					panel.Create(wheelhousetest.Values{
						"name": "Oakworks", "contact_email": "hello@example.com", "country": "SE", "active": true,
					}).AssertCreated()
				}

				got := panel.Record(1)
				if !allowed.view {
					got.AssertForbidden()

					return
				}
				got.AssertOK()
				seen := read[record](t, got)
				if seen.CanUpdate != allowed.update || seen.CanDelete != allowed.remove {
					t.Errorf("got update %v and delete %v", seen.CanUpdate, seen.CanDelete)
				}
				if got := answer[page](t, as(t, who+"@example.com"), "/resources/"+resource).CanCreate; got != allowed.create {
					t.Errorf("got create %v", got)
				}
				if !allowed.update {
					panel.Update(1, wheelhousetest.Values{"name": "Changed"}).AssertForbidden()
				}
				if !allowed.remove {
					panel.Delete(1).AssertForbidden()
				}
				if !allowed.create {
					panel.Create(wheelhousetest.Values{}).AssertForbidden()
				}
			})
		}
	}
}

// The whole life of a record: of a resource with a relationship, of a derived
// one and of one with a policy of its own.
func TestARecordCanBeMadeReadChangedAndDeleted(t *testing.T) {
	t.Parallel()

	for resource, values := range map[string]wheelhousetest.Values{
		"products":   {"name": "Ash stool", "category": 1},
		"categories": {"name": "Attic", "slug": "attic"},
		"customers":  {"name": "Ines Novak", "email": "ines@example.com", "region": "eu", "orders": 1, "joined_on": "2026-05-01"},
	} {
		t.Run(resource, func(t *testing.T) {
			t.Parallel()

			client := tests.New(t, nil)
			records := tests.As(t, client, "admin@example.com").Resource(resource)
			before := records.Keys()

			records.Create(values).AssertCreated()

			made := slices.DeleteFunc(records.Keys(), func(key string) bool { return slices.Contains(before, key) })
			if len(made) != 1 {
				t.Fatalf("got new records %v", made)
			}
			records.Record(made[0]).AssertOK()
			records.Update(made[0], wheelhousetest.Values{"name": "Renamed"}).AssertOK()
			client.AssertDatabaseHas(resource, map[string]any{"id": made[0], "name": "Renamed"})
			records.Delete(made[0]).AssertNoContent()
			// A product waits in the trash.
			if resource == "products" {
				records.AssertTrashed(made[0]).ForceDelete(made[0]).AssertNoContent()
			}
			client.AssertDatabaseMissing(resource, map[string]any{"id": made[0]})
		})
	}
}

func TestSupportOnlyReachesItsRegionsCustomers(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	customers := tests.As(t, client, "support@example.com").Resource("customers")
	abroad, own := customerIn(t, client, "us"), customerIn(t, client, "eu")

	customers.AssertSees(own).AssertDoesNotSee(abroad)
	// Nor can one be moved out of sight.
	customers.Update(own, wheelhousetest.Values{"region": "us"}).AssertForbidden()
}

func customerIn(t *testing.T, client *laraveltest.Client, region string) string {
	t.Helper()

	customer, err := model.Query[models.Customer]().WhereEq("region", region).OrderBy("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return strconv.FormatInt(customer.ID, 10)
}

func TestTheProductFormHasItsParts(t *testing.T) {
	t.Parallel()

	client := as(t, "admin@example.com")
	form := answer[struct {
		Fields []struct{ Name, Kind string }
		Layout struct {
			Children []struct{ Kind string }
		}
	}](t, client, "/resources/products/form")

	var fields, parts []string
	for _, f := range form.Fields {
		fields = append(fields, f.Name+":"+f.Kind)
	}
	for _, part := range form.Layout.Children {
		parts = append(parts, part.Kind)
	}
	want := []string{
		"name:text", "category:belongs_to", "price:money", "weight:decimal", "description:textarea",
		"stock:number", "restocked_at:datetime", "status:select", "available_on:date", "tags:belongs_to_many",
	}
	if !slices.Equal(fields, want) {
		t.Errorf("got fields %v", fields)
	}
	if !slices.Equal(parts, []string{"tabs", "side"}) {
		t.Errorf("got parts %v", parts)
	}
}
