// Package api is the contract of the panel's JSON API: its endpoints and the
// shapes they take and answer with. openapi.json is generated from it by
// go run ./tools/openapi.
package api

import "net/http"

type Meta struct {
	Version     string           `json:"version" required:"true" description:"The panel's version."`
	Brand       string           `json:"brand" required:"true" description:"What the panel calls itself."`
	Path        string           `json:"path" required:"true" description:"Where the panel is served."`
	Locale      string           `json:"locale" required:"true" description:"The request's language, such as en or pt-BR."`
	User        User             `json:"user" required:"true"`
	Navigation  []NavigationItem `json:"navigation" required:"true" nullable:"false" description:"The resources the user may open."`
	Preferences Preferences      `json:"preferences" required:"true"`
}

type User struct {
	Name  string `json:"name" required:"true"`
	Email string `json:"email" required:"true"`
}

type NavigationItem struct {
	Slug  string `json:"slug" required:"true"`
	Label string `json:"label" required:"true"`
	Icon  string `json:"icon" required:"true"`
	Group string `json:"group" required:"true" description:"The menu's heading, or empty."`
	Count bool   `json:"count" required:"true" description:"Whether to show how many records there are."`
}

type Preferences struct {
	Theme   string `json:"theme" required:"true" enum:"system,light,dark"`
	Sidebar string `json:"sidebar" required:"true" enum:"open,collapsed"`
}

type Counts struct {
	Counts map[string]int `json:"counts" required:"true" nullable:"false" description:"Records per resource."`
}

type Resource struct {
	Slug       string   `json:"slug" required:"true"`
	Label      string   `json:"label" required:"true"`
	Searchable bool     `json:"searchable" required:"true"`
	Sort       string   `json:"sort" required:"true" description:"The default order: a column, with - in front for descending."`
	PerPage    []int    `json:"per_page" required:"true" nullable:"false"`
	Columns    []Column `json:"columns" required:"true" nullable:"false"`
}

type Column struct {
	Name     string `json:"name" required:"true"`
	Label    string `json:"label" required:"true"`
	Kind     string `json:"kind" required:"true" enum:"text,number,decimal,money,badge,boolean,date,datetime"`
	Help     string `json:"help" required:"true"`
	Sortable bool   `json:"sortable" required:"true"`
	Since    bool   `json:"since" required:"true" description:"Show how long ago the date was."`
}

type Records struct {
	Data    []Record `json:"data" required:"true" nullable:"false"`
	Page    int      `json:"page" required:"true"`
	PerPage int      `json:"per_page" required:"true"`
	Total   *int     `json:"total" required:"true" description:"Null when the resource doesn't count."`
	HasMore bool     `json:"has_more" required:"true"`
	Sort    string   `json:"sort" required:"true" description:"The order used."`
}

type Record struct {
	Key   string          `json:"key" required:"true"`
	Cells map[string]Cell `json:"cells" required:"true" nullable:"false" description:"By column name."`
}

type Cell struct {
	Value    *string `json:"value" required:"true" description:"Null when there is none, or the user may not see it."`
	Label    string  `json:"label,omitempty" description:"What a badge says."`
	Tone     string  `json:"tone,omitempty" enum:"neutral,positive,warning,negative,info"`
	Currency string  `json:"currency,omitempty" description:"Money's value is in the currency's minor units."`
	Decimals *int    `json:"decimals,omitempty" description:"How many of the value's digits are decimals, where that isn't ISO 4217's number."`
}

type ResourceRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
}

type RecordsRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Page     int    `query:"page" minimum:"1"`
	PerPage  int    `query:"per_page" description:"Another size than the resource's means 25."`
	Sort     string `query:"sort" description:"A sortable column, with - in front for descending."`
	Search   string `query:"search" maxLength:"100"`
}

// ErrorBody has the framework's error shape.
type ErrorBody struct {
	Message string              `json:"message" required:"true"`
	Errors  map[string][]string `json:"errors,omitempty" description:"What is wrong with each input, on 422."`
}

type Operation struct {
	Method string
	// Path is below {path}/api/v1.
	Path    string
	ID      string
	Summary string
	// Request is a sample of what the endpoint takes, if anything.
	Request any
	// Status is the success status.
	Status int
	// Response is a sample of the success body's type, if there is one.
	Response any
	// Errors are the statuses it can fail with, besides 401 and 403.
	Errors []int
}

func Operations() []Operation {
	ok, missing, invalid := http.StatusOK, http.StatusNotFound, http.StatusUnprocessableEntity

	return []Operation{
		{Method: http.MethodGet, Path: "/meta", ID: "meta", Summary: "Describe the panel, the user and the menu.", Status: ok, Response: Meta{}},
		{Method: http.MethodGet, Path: "/counts", ID: "counts", Summary: "Count the records shown in the menu.", Status: ok, Response: Counts{}},
		{Method: http.MethodGet, Path: "/resources/{resource}", ID: "resource", Summary: "Describe a resource's list.", Request: ResourceRequest{}, Status: ok, Response: Resource{}, Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/resources/{resource}/records", ID: "records", Summary: "List a resource's records.", Request: RecordsRequest{}, Status: ok, Response: Records{}, Errors: []int{missing, invalid}},
		{Method: http.MethodPut, Path: "/preferences", ID: "preferences", Summary: "Remember the user's theme and sidebar.", Request: Preferences{}, Status: http.StatusNoContent, Errors: []int{invalid}},
	}
}
