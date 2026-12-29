// Command openapi writes the description of the panel's API to
// internal/api/openapi.json. Run it from the repository's root:
//
//	go run ./tools/openapi
//
// It is a module of its own, so that its dependencies never reach an
// application that installs the panel.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/swaggest/openapi-go"
	"github.com/swaggest/openapi-go/openapi31"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
)

const output = "internal/api/openapi.json"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "openapi:", err)
		os.Exit(1)
	}
}

func run() error {
	reflector := openapi31.NewReflector()
	reflector.Spec.Info.WithTitle("wheelhouse-go panel API").WithVersion("v1")
	reflector.Spec.WithServers(openapi31.Server{
		URL:       "{path}/api/v1",
		Variables: map[string]openapi31.ServerVariable{"path": {Default: "/admin"}},
	})

	for _, op := range api.Operations() {
		context, err := reflector.NewOperationContext(op.Method, op.Path)
		if err != nil {
			return err
		}
		context.SetID(op.ID)
		context.SetSummary(op.Summary)
		if op.Request != nil {
			context.AddReqStructure(op.Request)
		}
		if op.Body != nil {
			context.AddReqStructure(op.Body)
		}
		if len(op.Files) == 0 {
			context.AddRespStructure(op.Response, openapi.WithHTTPStatus(op.Status))
		}
		if op.Accepted != nil {
			context.AddRespStructure(op.Accepted, openapi.WithHTTPStatus(http.StatusAccepted))
		}
		for _, contentType := range op.Files {
			context.AddRespStructure(nil, openapi.WithHTTPStatus(op.Status), openapi.WithContentType(contentType))
		}
		for _, status := range append([]int{http.StatusUnauthorized, http.StatusForbidden}, op.Errors...) {
			var body any = api.ErrorBody{}
			if status == http.StatusConflict {
				body = api.Conflict{}
				if op.ID == "editField" {
					body = api.FieldConflict{}
				}
			}
			context.AddRespStructure(body, openapi.WithHTTPStatus(status))
		}
		if err := reflector.AddOperation(context); err != nil {
			return err
		}
	}

	return write(reflector.Spec)
}

// Keys are sorted so that the output is stable.
func write(spec *openapi31.Spec) error {
	data, err := spec.MarshalJSON()
	if err != nil {
		return err
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		return err
	}
	data, err = json.MarshalIndent(tree, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(output, append(data, '\n'), 0o600)
}
