package api_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func panel() *wheelhouse.Panel[testapp.User] {
	return wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.Brand.Name = "Acme"
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
	})
}

func TestMeta(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		env          map[string]string
		path, locale string
	}{
		"by default": {map[string]string{}, "/admin", "en"},
		"moved, in another language": {
			map[string]string{"WHEELHOUSE_PATH": "/back-office", "APP_LOCALE": "pt_BR"},
			"/back-office", "pt-BR",
		},
	} {
		client := testapp.New(t, panel(), laraveltest.Env(test.env))
		user := testapp.User{Name: "Ana", Email: "ana@example.com"}
		if err := model.Create(client.Context(), &user); err != nil {
			t.Fatal(err)
		}

		client.GetJSON(test.path+"/api/v1/meta").AssertUnauthorized().AssertJSONPath("message", "Unauthenticated.")

		res := client.ActingAs(&user).GetJSON(test.path + "/api/v1/meta")
		res.AssertOK()
		var got map[string]string
		if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
			t.Fatal(name, err)
		}
		want := map[string]string{"version": wheelhouse.Version, "brand": "Acme", "path": test.path, "locale": test.locale}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestEveryOperationIsARouteAndEveryRouteAnOperation(t *testing.T) {
	t.Parallel()

	options := testapp.Options(panel())
	options.Config, options.Env = laraveltest.Config(), config.NewEnv(nil)
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}

	var routes, operations []string
	for _, route := range app.Routes() {
		if !strings.HasPrefix(route.URI, "/admin/api/v1") {
			continue
		}
		for _, method := range route.Methods {
			if method != "HEAD" {
				routes = append(routes, method+" "+route.URI)
			}
		}
	}
	for _, op := range api.Operations() {
		operations = append(operations, op.Method+" /admin/api/v1"+op.Path)
	}
	slices.Sort(routes)
	slices.Sort(operations)

	if len(operations) == 0 || !slices.Equal(routes, operations) {
		t.Fatalf("routes %v\noperations %v", routes, operations)
	}
}

func TestTheDescriptionListsEveryOperation(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		OpenAPI string `json:"openapi"`
		Paths   map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}

	if spec.OpenAPI != "3.1.0" {
		t.Errorf("got openapi %q", spec.OpenAPI)
	}
	for _, op := range api.Operations() {
		if got := spec.Paths[op.Path][strings.ToLower(op.Method)].OperationID; got != op.ID {
			t.Errorf("%s %s: got operationId %q, want %q: run go run ./tools/openapi", op.Method, op.Path, got, op.ID)
		}
	}
}
