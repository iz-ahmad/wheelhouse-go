package spec

import (
	"context"
	"reflect"
)

// Action is something that can be done with a resource, without its types.
type Action struct {
	Name, Label, Icon, Confirm string
	// Page acts on no record, and Single on one at a time.
	Danger, Single, Page bool
	Form                 *Node
	// Model is nil for a page action, and User without Can.
	Model, User reflect.Type
	// Can and Applies take a pointer to the model, and nil for a page action.
	Can     func(ctx context.Context, record any) error
	Applies func(record any) bool
	Run     func(ctx context.Context, record any, values map[string]any) (message, to string, err error)
}
