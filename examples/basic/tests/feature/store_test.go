package feature_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func as(t *testing.T, email string) *laraveltest.Client {
	t.Helper()

	client := tests.New(t, map[string]string{"APP_ENV": "local"}).WithHeader("Sec-Fetch-Site", "same-origin")
	client.Post("/dev/login/"+email, nil).AssertStatus(http.StatusNoContent)

	return client
}

func answer[T any](t *testing.T, client *laraveltest.Client, path string) T {
	t.Helper()

	res := client.GetJSON("/admin/api/v1" + path)
	res.AssertOK()
	var out T
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatal(err)
	}

	return out
}

type menu struct {
	Navigation []struct{ Slug, Group string }
}

type records struct {
	Data []struct {
		Cells map[string]struct{ Value *string }
	}
	Total int
}

func TestWhatEachUserFindsInTheMenu(t *testing.T) {
	t.Parallel()

	for email, want := range map[string][]string{
		"admin@example.com":   {"Shop/products", "/categories", "People/customers", "/suppliers", "/users"},
		"support@example.com": {"Shop/products", "/categories", "People/customers", "/users"},
	} {
		var got []string
		for _, item := range answer[menu](t, as(t, email), "/meta").Navigation {
			got = append(got, item.Group+"/"+item.Slug)
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v", email, got)
		}
	}
}

func TestTheStoreHasSomethingToShow(t *testing.T) {
	t.Parallel()

	admin := as(t, "admin@example.com")

	for slug, total := range map[string]int{"products": 128, "categories": 8, "customers": 40, "suppliers": 0} {
		if got := answer[records](t, admin, "/resources/"+slug+"/records").Total; got != total {
			t.Errorf("%s: got %d, want %d", slug, got, total)
		}
	}
	if got := answer[records](t, admin, "/resources/products/records?search=50%25"); got.Total != 1 {
		t.Errorf("searching 50%%: got %d", got.Total)
	}
}

func TestSupportSeesOnlyItsOwn(t *testing.T) {
	t.Parallel()

	sam := as(t, "support@example.com")

	if got := answer[records](t, sam, "/resources/customers/records").Total; got != 15 {
		t.Errorf("got %d customers", got)
	}
	sam.GetJSON("/admin/api/v1/resources/suppliers").AssertForbidden()
	sam.GetJSON("/admin/api/v1/resources/suppliers/records").AssertForbidden()
}
