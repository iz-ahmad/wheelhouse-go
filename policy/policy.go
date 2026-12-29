// Package policy says who may do what with a resource's records, using the
// application's own abilities.
//
//	func (Companies) Policy() policy.Policy {
//		return policy.For[models.User, models.Company]{
//			ViewAny: policies.ViewAnyCompany,
//			View:    policies.ViewCompany,
//			Update:  policies.UpdateCompany,
//			Scope:   policies.OwnCompanies,
//		}
//	}
package policy

import (
	"context"
	"fmt"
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
	// MayView, MayUpdate, MayDelete, MayRestore and MayForceDelete answer for
	// one record, a pointer to the model, and MayCreate for a new one.
	MayView(ctx context.Context, record any) error
	MayCreate(ctx context.Context) error
	MayUpdate(ctx context.Context, record any) error
	MayDelete(ctx context.Context, record any) error
	MayRestore(ctx context.Context, record any) error
	MayForceDelete(ctx context.Context, record any) error
	// MayExport says whether the user may take the list away as a file.
	MayExport(ctx context.Context) error
	// Has says whether "view", "create", "update", "delete", "restore",
	// "forceDelete" or "export" has an ability.
	Has(operation string) bool
	Visible(ctx context.Context) records.Scope
}

// For is the policy of the records of T for the application's user type U.
type For[U auth.Authenticatable, T any] struct {
	// ViewAny decides who may open the list. Nil means nobody.
	ViewAny func() auth.Ability[U]
	// View decides who may see one record. Without it no record can be opened.
	View func(record *T) auth.Ability[U]
	// Create decides who may add records. Nil means nobody.
	Create func() auth.Ability[U]
	// Update decides who may change a record. It needs View.
	Update func(record *T) auth.Ability[U]
	// Delete decides who may delete a record. It needs View. A model with a
	// deleted_at is moved to the trash by it.
	Delete func(record *T) auth.Ability[U]
	// Restore decides who may take a record out of the trash. It needs View.
	Restore func(record *T) auth.Ability[U]
	// ForceDelete decides who may delete a record in the trash for good. It
	// needs View.
	ForceDelete func(record *T) auth.Ability[U]
	// Export decides who may take the list away as a file, with ViewAny. Nil
	// means nobody.
	Export func() auth.Ability[U]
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

// Problems reports a policy that doesn't say which records are visible, or
// that lets records be changed that nobody can open.
func (p For[U, T]) Problems() []string {
	var problems []string
	switch {
	case p.Scope == nil && !p.AllRecords:
		problems = append(problems, "Scope is missing: say which records are visible, or set AllRecords")
	case p.Scope != nil && p.AllRecords:
		problems = append(problems, "Scope and AllRecords are both set: keep one")
	}
	if p.View == nil && (p.Update != nil || p.Delete != nil || p.Restore != nil || p.ForceDelete != nil) {
		problems = append(problems, "View is missing, so the record's page couldn't open")
	}

	return problems
}

// MayView asks View about a *T.
func (p For[U, T]) MayView(ctx context.Context, record any) error {
	return onRecord[U](ctx, p.View, record)
}

// MayCreate asks Create.
func (p For[U, T]) MayCreate(ctx context.Context) error {
	return ask[U](ctx, p.Create)
}

// MayUpdate asks Update about a *T.
func (p For[U, T]) MayUpdate(ctx context.Context, record any) error {
	return onRecord[U](ctx, p.Update, record)
}

// MayDelete asks Delete about a *T.
func (p For[U, T]) MayDelete(ctx context.Context, record any) error {
	return onRecord[U](ctx, p.Delete, record)
}

// MayRestore asks Restore about a *T.
func (p For[U, T]) MayRestore(ctx context.Context, record any) error {
	return onRecord[U](ctx, p.Restore, record)
}

// MayForceDelete asks ForceDelete about a *T.
func (p For[U, T]) MayForceDelete(ctx context.Context, record any) error {
	return onRecord[U](ctx, p.ForceDelete, record)
}

// MayExport asks Export.
func (p For[U, T]) MayExport(ctx context.Context) error {
	return ask[U](ctx, p.Export)
}

// Has says whether the operation has an ability.
func (p For[U, T]) Has(operation string) bool {
	switch operation {
	case "view":
		return p.View != nil
	case "create":
		return p.Create != nil
	case "update":
		return p.Update != nil
	case "delete":
		return p.Delete != nil
	case "restore":
		return p.Restore != nil
	case "forceDelete":
		return p.ForceDelete != nil
	case "export":
		return p.Export != nil
	default:
		return false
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

func onRecord[U auth.Authenticatable, T any](ctx context.Context, ability func(*T) auth.Ability[U], record any) error {
	r, ok := record.(*T)
	if !ok || r == nil {
		return fmt.Errorf("policy: the record is a %T, not a *%s", record, reflect.TypeFor[T]())
	}
	if ability == nil {
		return ask[U](ctx, nil)
	}

	return ask(ctx, func() auth.Ability[U] { return ability(r) })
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
