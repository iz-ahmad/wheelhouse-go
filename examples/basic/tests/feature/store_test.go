package feature_test

import (
	"encoding/json"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/tests"
)

func as(t *testing.T, email string) *laraveltest.Client {
	t.Helper()

	return tests.SignIn(t, email)
}

func answer[T any](t *testing.T, client *laraveltest.Client, path string) T {
	t.Helper()

	return read[T](t, client.GetJSON("/admin/api/v1"+path))
}

func read[T any](t *testing.T, res *webtest.Response) T {
	t.Helper()

	res.AssertOK()
	var out T
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatal(err)
	}

	return out
}

type records struct {
	Data []struct {
		Cells map[string]struct{ Value *string }
	}
	Total int
}

func TestWhatEachUserFindsInTheMenu(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)

	tests.As(t, client, "admin@example.com").AssertMenu("products", "categories", "customers", "suppliers", "tags", "users", "events", "notes")
	tests.As(t, client, "support@example.com").AssertMenu("products", "categories", "customers", "tags", "users", "events", "notes")
	tests.As(t, client, "member@example.com").AssertClosed()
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
	tests.As(t, sam, "support@example.com").Resource("suppliers").AssertClosed()
}
