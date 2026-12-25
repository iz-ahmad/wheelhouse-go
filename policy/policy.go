// Package policy says who may do what with a resource's records, using the
// application's own abilities.
//
//	func (Companies) Policy() policy.Policy {
//		return policy.For[models.User, models.Company]{
//			ViewAny: policies.ViewAnyCompany,
//			Scope:   policies.OwnCompanies,
//		}
//	}
package policy

import (
	"context"
	"reflect"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// Policy is implemented by [For].
type Policy interface {
	UserType() reflect.Type
	ModelType() reflect.Type
	// Problems lists what is missing, for startup to report.
	Problems() []string
	// MayViewAny returns nil, a *auth.Denial, or why it couldn't be decided.
	MayViewAny(ctx context.Context) error
	Visible(ctx context.Context) records.Scope
}

// For is the policy of the records of T for the application's user type U.
type For[U auth.Authenticatable, T any] struct {
	// ViewAny decides who may open the list. Nil means nobody.
	ViewAny func() auth.Ability[U]
	// Scope limits which records exist for the user, wherever the panel reads
	// them. Set Scope or AllRecords.
	Scope func(ctx context.Context, q *model.Builder[T]) *model.Builder[T]
	// AllRecords says that whoever may see the list sees every record.
	AllRecords bool
}

// UserType returns U.
func (For[U, T]) UserType() reflect.Type {
	return reflect.TypeFor[U]()
}

// ModelType returns T.
func (For[U, T]) ModelType() reflect.Type {
	return reflect.TypeFor[T]()
}

// Problems reports a policy that doesn't say which records are visible.
func (p For[U, T]) Problems() []string {
	switch {
	case p.Scope == nil && !p.AllRecords:
		return []string{"Scope is missing: say which records are visible, or set AllRecords"}
	case p.Scope != nil && p.AllRecords:
		return []string{"Scope and AllRecords are both set: keep one"}
	default:
		return nil
	}
}

// MayViewAny asks ViewAny.
func (p For[U, T]) MayViewAny(ctx context.Context) error {
	return ask[U](ctx, p.ViewAny)
}

// Visible is Scope for the user in ctx.
func (p For[U, T]) Visible(ctx context.Context) records.Scope {
	switch {
	case p.Scope != nil:
	case p.AllRecords:
		return records.Everything
	default:
		return nil
	}

	return func(query any) any {
		q, ok := query.(*model.Builder[T])
		if !ok {
			return nil
		}

		return p.Scope(ctx, q)
	}
}

// An operation nobody has given an ability is refused.
func ask[U auth.Authenticatable](ctx context.Context, ability func() auth.Ability[U]) error {
	if ability != nil {
		if check := ability(); check != nil {
			return auth.Authorize(ctx, check)
		}
	}

	return auth.Deny("This action is unauthorized.")
}
