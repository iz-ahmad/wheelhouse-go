// Package resource describes what the panel manages: one resource for each
// model that has screens.
//
//	type Posts struct{ resource.Base[models.Post] }
package resource

import (
	"reflect"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// Meta is how the panel names a resource.
type Meta struct {
	// Slug names the resource in URLs, such as "blog-posts".
	Slug string
	// Label is shown in the panel, such as "Blog posts".
	Label string
}

// Resource is a model the panel manages. Embed [Base].
type Resource interface {
	ModelType() reflect.Type
	Records() records.Source
}

// Base gives a resource its model, T.
type Base[T any] struct{}

// ModelType returns T.
func (Base[T]) ModelType() reflect.Type {
	return reflect.TypeFor[T]()
}

// Records reads T's records for the panel.
func (Base[T]) Records() records.Source {
	return records.Of[T]()
}
