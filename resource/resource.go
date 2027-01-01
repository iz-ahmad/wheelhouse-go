// Package resource describes what the panel manages: one resource for each
// model that has screens.
//
// A model alone is enough:
//
//	cfg.Resources = []resource.Resource{resource.Of[models.Post]()}
//
// To change what the panel derives from the model, embed [Base] and write any
// of Meta, Table, Form, Filters, Tabs and Policy, Actions for what else can be
// done with the records, and Detail for a page to read one on:
//
//	type Posts struct{ resource.Base[models.Post] }
//
//	func (Posts) Meta() resource.Meta { return resource.Meta{Group: "Blog"} }
package resource

import (
	"reflect"
	"slices"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// Meta is how the panel names and orders a resource. A field left empty is
// derived from the model.
type Meta struct {
	// Slug names the resource in URLs, such as "blog-posts".
	Slug string
	// Label is shown in the panel, such as "Blog posts".
	Label string
	// Singular names one record, as in "New company".
	Singular string
	// Icon is the menu's icon, such as "file-text".
	Icon string
	// Group puts the resource under a heading in the menu.
	Group string
	// DefaultSort is a column, with "-" in front for descending.
	DefaultSort string
	// Count shows how many records there are in the menu.
	Count bool
	// Total says how the records of the list, its tabs and the menu are
	// counted, such as CappedTotal for a very large table.
	Total Total
	// Paging is how the list is paged. CursorPaging stays fast however far in,
	// for a very large table.
	Paging Paging
	// NoTrash deletes records for good, and lists those with a deleted_at,
	// for a model that would have a trash.
	NoTrash bool
	// NoAdvancedFilter leaves the advanced filter out of the list.
	NoAdvancedFilter bool
	// NoBulkDelete leaves deleting to one record at a time.
	NoBulkDelete bool
	// NoDrafts keeps what is typed into this resource's forms out of the
	// browser's storage.
	NoDrafts bool
	// EngineSearch searches with the application's SEARCH_ENGINE, Meilisearch
	// or Typesense. The searchable columns' fields need a search tag.
	EngineSearch bool
	// NoGlobalSearch leaves the resource out of the panel's Ctrl+K search.
	NoGlobalSearch bool
}

// Total is how a resource's records are counted.
type Total int

const (
	// ExactTotal counts them on every request.
	ExactTotal Total = iota
	// CachedTotal keeps a count, and the totals, for a minute. A write
	// through the panel starts them afresh.
	CachedTotal
	// CappedTotal stops at 10,000 and shows "10,000+".
	CappedTotal
	// NoTotal counts nothing.
	NoTotal
)

// Paging is how a list is paged.
type Paging int

const (
	// NumberedPaging has page numbers.
	NumberedPaging Paging = iota
	// CursorPaging has only Previous and Next, and sorts only columns that
	// can't be empty.
	CursorPaging
)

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

// Derived is the resource of a model with no code of its own. Make one with
// [Of].
type Derived[T any] struct {
	Base[T]
	except, only []string
}

// Of manages T with screens derived from the model.
func Of[T any]() Derived[T] {
	return Derived[T]{}
}

// Except leaves columns out.
func (d Derived[T]) Except(names ...string) Derived[T] {
	d.except = append(slices.Clone(d.except), names...)

	return d
}

// Only shows these columns and no others, in this order.
func (d Derived[T]) Only(names ...string) Derived[T] {
	d.only = append(slices.Clone(d.only), names...)

	return d
}

// Trim is what Except and Only were given.
func (d Derived[T]) Trim() (except, only []string) {
	return slices.Clone(d.except), slices.Clone(d.only)
}
