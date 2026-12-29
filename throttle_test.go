package wheelhouse_test

import (
	"net/http"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

const shopAPI = "/admin/api/v1/resources/products"

// limited checks a refusal that says when to come back.
func limited(t *testing.T, res *webtest.Response) {
	t.Helper()

	res.AssertStatus(http.StatusTooManyRequests)
	if got := res.Header.Get("Retry-After"); got == "" || got == "0" {
		t.Errorf("Retry-After: got %q", got)
	}
}

// ben is a second user who may open the panel.
func ben(t *testing.T, client *laraveltest.Client, admin bool) *testapp.User {
	t.Helper()

	user := &testapp.User{Name: "Ben", Email: "ben@example.com", Password: "x", IsAdmin: admin}
	seed(t, client, user)

	return user
}

func TestExportsAreLimited(t *testing.T) {
	t.Parallel()

	client, _ := exportShop(t, true, nil)
	// A limit refills as time passes, and the requests take a while.
	client.Freeze()
	export := func() *webtest.Response { return client.PostJSON(exportsBase+"products/export", asCSV) }

	for range 10 {
		export().AssertOK()
	}
	limited(t, export())

	client.ActingAs(ben(t, client, true)).PostJSON(exportsBase+"products/export", asCSV).AssertOK()
	limited(t, export())

	// A minute gives ten more, until the day's hundred are spent.
	for range 9 {
		client.Travel(time.Minute)
		for range 10 {
			export().AssertOK()
		}
	}
	client.Travel(time.Minute)
	limited(t, export())
}

func TestSearchingIsLimited(t *testing.T) {
	t.Parallel()

	client := store(t)
	client.Freeze()
	seed(t, client, goods("Saw"))

	for range 240 {
		client.GetJSON(shopAPI + "/records?search=saw").AssertOK()
	}

	for _, path := range []string{
		"/records?search=saw",
		"/matching?search=saw",
		"/totals?search=saw",
		"/options/category_id",
		"/filters/category_id/options",
	} {
		limited(t, client.GetJSON(shopAPI+path))
	}
	// Reading on without a search costs nothing.
	client.GetJSON(shopAPI + "/records").AssertOK()
	client.GetJSON(shopAPI + "/totals").AssertOK()
	client.GetJSON(shopAPI + "/records?search=%20").AssertOK()
	client.ActingAs(ben(t, client, false)).GetJSON(shopAPI + "/records?search=saw").AssertOK()
}

func TestChangesAreLimited(t *testing.T) {
	t.Parallel()

	client := store(t)
	client.Freeze()
	seed(t, client, goods("Saw"))
	saw, err := model.Query[testapp.Product]().WhereEq("name", "Saw").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	for range 300 {
		client.DeleteJSON(shopAPI + "/records/999999").AssertNotFound()
	}

	key := itoa(saw.ID)
	limited(t, client.DeleteJSON(shopAPI+"/records/"+key))
	limited(t, client.PostJSON(shopAPI+"/records", map[string]any{}))
	limited(t, client.PutJSON(shopAPI+"/records/"+key, map[string]any{}))
	limited(t, client.PatchJSON(shopAPI+"/records/"+key, map[string]any{}))
	limited(t, client.PostJSON(shopAPI+"/trash/"+key+"/restore", nil))
	limited(t, client.DeleteJSON(shopAPI+"/trash/"+key))
	limited(t, client.PostJSON(shopAPI+"/actions/delete/selection", map[string]any{"_keys": []string{key}}))
	limited(t, client.PostJSON(shopAPI+"/actions/none", map[string]any{}))
	limited(t, client.PostJSON(shopAPI+"/records/"+key+"/actions/none", map[string]any{}))
	// Nothing was changed, and reading goes on.
	client.GetJSON(shopAPI + "/records/" + key).AssertOK()

	client.Travel(time.Second)
	client.DeleteJSON(shopAPI + "/records/" + key).AssertStatus(http.StatusNoContent)
}

func TestALiveCheckIsNoChange(t *testing.T) {
	t.Parallel()

	client := store(t)
	client.Freeze()
	seed(t, client, goods("Saw"))
	check := func() *webtest.Response {
		return client.WithPrecognition().PostJSON(shopAPI+"/records", map[string]any{"name": "Drill"})
	}

	for range 240 {
		if res := check(); res.Status == http.StatusTooManyRequests {
			t.Fatalf("a live check was refused early: %s", res.Body)
		}
	}

	// Live checks count with searches.
	limited(t, check())
	limited(t, client.GetJSON(shopAPI+"/records?search=saw"))
	// Those 241 checks took nothing from the changes.
	for range 300 {
		client.DeleteJSON(shopAPI + "/records/999999").AssertNotFound()
	}
}

// A store with no table fails every count.
func TestABrokenCacheStopsExportsAndNothingElse(t *testing.T) {
	t.Parallel()

	client, _ := exportShop(t, true, nil, laraveltest.Env(map[string]string{"CACHE_STORE": "database"}))

	client.PostJSON(exportsBase+"products/export", asCSV).AssertStatus(http.StatusInternalServerError)
	client.GetJSON("/admin/api/v1/search?search=chair").AssertStatus(http.StatusInternalServerError)
	client.GetJSON(exportsBase + "products/records?search=chair").AssertOK()
	client.DeleteJSON(exportsBase + "products/records/999999").AssertNotFound()
}
