// Package resource describes what the panel manages: one resource for each
// model that has screens.
//
//	type Posts struct{ resource.Base[models.Post] }
//
//	func (Posts) Meta() resource.Meta {
//		return resource.Meta{Slug: "posts", Label: "Posts"}
//	}
package resource

import "reflect"

// Meta is how the panel names a resource.
type Meta struct {
	// Slug names the resource in URLs, such as "blog-posts".
	Slug string
	// Label is shown in the panel, such as "Blog posts".
	Label string
}

// Resource is a model the panel manages. Embed [Base] and write Meta.
type Resource interface {
	Meta() Meta
	ModelType() reflect.Type
}

// Base gives a resource its model, T.
type Base[T any] struct{}

// ModelType returns T.
func (Base[T]) ModelType() reflect.Type {
	return reflect.TypeFor[T]()
}
