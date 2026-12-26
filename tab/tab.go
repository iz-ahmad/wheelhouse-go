// Package tab describes the tabs above a resource's list.
//
//	func (Products) Tabs() []tab.Tab {
//		return []tab.Tab{
//			tab.All(),
//			tab.Where("live", func(_ context.Context, q *model.Builder[models.Product]) *model.Builder[models.Product] {
//				return q.Where("status", "=", models.Live)
//			}),
//		}
//	}
//
// The first tab is the one a list opens on. A tab narrows what the policy's
// Scope allows and can't widen it, so it isn't a permission. Every method
// returns a changed copy.
package tab

import (
	"context"
	"reflect"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// Tab is one view of a list's records.
type Tab struct {
	name, label string
	noCount     bool
	model       reflect.Type
	narrow      func(ctx context.Context) records.Scope
}

// All shows every record.
func All() Tab {
	return Tab{name: "all"}
}

// Where shows the records the query keeps. The name is in the list's address:
// lowercase words with dashes. The function has the shape of a policy's Scope.
func Where[T any](name string, where func(ctx context.Context, q *model.Builder[T]) *model.Builder[T]) Tab {
	return Tab{
		name:  name,
		model: reflect.TypeFor[T](),
		narrow: func(ctx context.Context) records.Scope {
			return func(query any) any {
				q, ok := query.(*model.Builder[T])
				if !ok || where == nil {
					return nil
				}

				return where(ctx, q)
			}
		},
	}
}

// Label replaces the label made from the name.
func (t Tab) Label(label string) Tab {
	t.label = label

	return t
}

// NoCount leaves the number of records off the tab, for one that is slow to
// count.
func (t Tab) NoCount() Tab {
	t.noCount = true

	return t
}

// Name is the tab's name.
func (t Tab) Name() string { return t.name }

// Text is the label set with Label, or empty.
func (t Tab) Text() string { return t.label }

// Counted says whether the tab shows how many records it has.
func (t Tab) Counted() bool { return !t.noCount }

// ModelType is the model the tab queries, nil for All.
func (t Tab) ModelType() reflect.Type { return t.model }

// Narrow is the tab's query for the user in ctx, nil when it keeps everything.
func (t Tab) Narrow(ctx context.Context) records.Scope {
	if t.narrow == nil {
		return nil
	}

	return t.narrow(ctx)
}
