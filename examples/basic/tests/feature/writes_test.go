package feature_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
)

type record struct {
	Version   string
	CanUpdate bool `json:"can_update"`
	CanDelete bool `json:"can_delete"`
	Values    map[string]struct{ Value *string }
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

				client := as(t, who+"@example.com")
				base := "/admin/api/v1/resources/" + resource

				// No supplier is seeded, so that a list has nothing to show.
				if resource == "suppliers" && allowed.create {
					client.PostJSON(base+"/records", map[string]any{
						"name": "Oakworks", "contact_email": "hello@example.com", "country": "SE", "active": "true",
					}).AssertStatus(http.StatusCreated)
				}

				got := client.GetJSON(base + "/records/1")

				if !allowed.view {
					got.AssertStatus(http.StatusForbidden)

					return
				}
				got.AssertOK()
				seen := answer[record](t, client, "/resources/"+resource+"/records/1")
				if seen.CanUpdate != allowed.update || seen.CanDelete != allowed.remove {
					t.Errorf("got update %v and delete %v", seen.CanUpdate, seen.CanDelete)
				}
				if got := answer[page](t, client, "/resources/"+resource).CanCreate; got != allowed.create {
					t.Errorf("got create %v", got)
				}
				if !allowed.update {
					client.PutJSON(base+"/records/1", map[string]any{"name": "Changed", "_version": seen.Version}).
						AssertStatus(http.StatusForbidden)
				}
				if !allowed.remove {
					client.DeleteJSON(base + "/records/1").AssertStatus(http.StatusForbidden)
				}
				if !allowed.create {
					client.PostJSON(base+"/records", map[string]any{}).AssertStatus(http.StatusForbidden)
				}
			})
		}
	}
}

func TestSupportOnlyReachesItsRegionsCustomers(t *testing.T) {
	t.Parallel()

	client := as(t, "support@example.com")
	path := "/admin/api/v1/resources/customers/records/"
	abroad := customerIn(t, client, "us")

	client.GetJSON(path + abroad).AssertNotFound()
	client.DeleteJSON(path + abroad).AssertNotFound()

	own := customerIn(t, client, "eu")
	seen := answer[record](t, client, "/resources/customers/records/"+own)
	body := map[string]any{"_version": seen.Version}
	for name, v := range seen.Values {
		body[name] = v.Value
	}
	body["region"] = "us"
	client.PutJSON(path+own, body).AssertForbidden()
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
		"name:text", "category:belongs_to", "price:money", "weight:decimal",
		"stock:number", "restocked_at:datetime", "status:select", "available_on:date",
	}
	if !slices.Equal(fields, want) {
		t.Errorf("got fields %v", fields)
	}
	if !slices.Equal(parts, []string{"tabs", "side"}) {
		t.Errorf("got parts %v", parts)
	}
}
