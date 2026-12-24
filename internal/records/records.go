// Package records is the only place the panel starts a query, so that nothing
// it shows can skip a policy's scope.
package records

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/model"
)

// Scope narrows a *model.Builder[T] to the records a user may see.
type Scope func(query any) any

// Everything leaves every record visible.
func Everything(query any) any {
	return query
}

// Source reads one model's records.
type Source interface {
	ModelType() reflect.Type
	Count(ctx context.Context, scope Scope) (int, error)
}

// Of reads T's records.
func Of[T any]() Source {
	return source[T]{}
}

type source[T any] struct{}

func (source[T]) ModelType() reflect.Type {
	return reflect.TypeFor[T]()
}

// Every read starts here. A scope's conditions are kept in parentheses, and
// its order is dropped so that sorting stays the panel's.
func (s source[T]) query(scope Scope) (*model.Builder[T], error) {
	if scope == nil {
		return nil, fmt.Errorf("wheelhouse: no scope for %s: a list needs a policy's Scope or AllRecords", s.ModelType())
	}

	var failure error
	scoped := model.Query[T]().Scope(func(q *model.Builder[T]) *model.Builder[T] {
		narrowed, ok := scope(q).(*model.Builder[T])
		if !ok || narrowed == nil {
			failure = fmt.Errorf("wheelhouse: policy for %s: Scope returned nil: return the query it was given", s.ModelType())

			return q
		}

		return narrowed
	})
	if failure != nil {
		return nil, failure
	}

	return scoped.Reorder(), nil
}

func (s source[T]) Count(ctx context.Context, scope Scope) (int, error) {
	q, err := s.query(scope)
	if err != nil {
		return 0, err
	}

	return q.Count(ctx)
}
