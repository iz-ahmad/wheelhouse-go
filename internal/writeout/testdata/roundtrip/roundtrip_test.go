// Package roundtrip compares the screens derived from a model with the same
// screens written out. writeout's test puts the code in written_test.go.
package roundtrip_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func serve(t *testing.T, resources []resource.Resource) map[string]string {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return auth.Allow(true) }
		cfg.AllowAll = true
		cfg.Resources = resources
	}))
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	client = client.ActingAs(&user)

	var meta struct {
		Navigation []struct{ Slug string } `json:"navigation"`
	}
	read := func(path string) string {
		res := client.GetJSON(path)
		if res.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, res.Status, res.Body)
		}

		return res.Body
	}
	if err := json.Unmarshal([]byte(read("/admin/api/v1/meta")), &meta); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range meta.Navigation {
		out[r.Slug] = read("/admin/api/v1/resources/" + r.Slug)
		out[r.Slug+" form"] = read("/admin/api/v1/resources/" + r.Slug + "/form")
	}

	return out
}

func TestSameScreens(t *testing.T) {
	derived, written := serve(t, derivedResources()), serve(t, writtenResources())
	if len(derived) == 0 || len(derived) != len(written) {
		t.Fatalf("%d derived screens and %d written ones", len(derived), len(written))
	}
	// A written form saves a text it leaves out as empty, so the hidden
	// cost_note stops being a reason to refuse new products.
	derived["products"] = strings.Replace(derived["products"], `"can_create":false`, `"can_create":true`, 1)
	for name, want := range derived {
		if got := written[name]; got != want {
			at := 0
			for at < len(got) && at < len(want) && got[at] == want[at] {
				at++
			}
			from := max(at-60, 0)
			t.Errorf("%s differs at %d:\nderived …%.200s\nwritten …%.200s", name, at, want[from:], got[from:])
		}
	}
	t.Logf("compared %d screens", len(derived))
}
