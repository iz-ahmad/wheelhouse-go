package spec

import (
	"context"
	"net/http"
	"reflect"
)

// Action is something that can be done with a resource, without its types.
type Action struct {
	Name, Label, Icon, Confirm string
	// Page acts on no record, and Single on one at a time.
	Danger, Single, Page bool
	// NoQueue keeps a run of it in the page.
	NoQueue bool
	Form    *Node
	// Model is nil for a page action, and User without Can.
	Model, User reflect.Type
	// Can and Applies take a pointer to the model, and nil for a page action.
	Can     func(ctx context.Context, record any) error
	Applies func(record any) bool
	Run     func(ctx context.Context, record any, values map[string]any) (message, to string, err error)
}

// Refusal is an action's own answer that it won't do what was asked.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// StatusCode is 422 Unprocessable Content.
func (Refusal) StatusCode() int { return http.StatusUnprocessableEntity }
