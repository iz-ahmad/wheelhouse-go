// Package api is the contract of the panel's JSON API: its endpoints and the
// shapes they answer with. openapi.json is generated from it by
// go run ./tools/openapi.
package api

import "net/http"

// Meta is what the interface needs to know about the panel it talks to.
type Meta struct {
	Version string `json:"version" required:"true" description:"The panel's version."`
	Brand   string `json:"brand" required:"true" description:"What the panel calls itself."`
	Path    string `json:"path" required:"true" description:"Where the panel is served."`
	Locale  string `json:"locale" required:"true" description:"The request's language, such as en or pt-BR."`
}

// ErrorBody is how the API says a request failed: the framework's own shape.
type ErrorBody struct {
	Message string              `json:"message" required:"true"`
	Errors  map[string][]string `json:"errors,omitempty" description:"What is wrong with each input, on 422."`
}

// Operation is one endpoint of the API.
type Operation struct {
	Method string
	// Path is below the panel's {path}/api/v1.
	Path    string
	ID      string
	Summary string
	// Response is a value of the type a successful request answers with.
	Response any
}

// Operations are the API's endpoints. The panel registers a route for each.
func Operations() []Operation {
	return []Operation{
		{Method: http.MethodGet, Path: "/meta", ID: "meta", Summary: "Describe the panel.", Response: Meta{}},
	}
}
