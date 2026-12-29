// Package action describes what people can do with a resource's records,
// beyond reading and editing them:
//
//	func (Products) Actions() []action.Action {
//		return []action.Action{
//			action.Each("publish", publish).Can(policies.UpdateProduct),
//		}
//	}
//
//	func publish(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
//		return action.Result{}, model.Update(ctx, p, db.Values{"status": models.Live})
//	}
//
// An action made with [Each] runs on one record at a time, inside a transaction
// that has the record locked: use the ctx it is given. One made with [Page]
// runs on no record. Every method returns a changed copy.
package action

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/layout"
)

// Action is made with [Each] or [Page].
type Action interface{ Spec() spec.Action }

// Result is what an action answers with when it succeeds.
type Result struct {
	// Message is shown to the person. Empty says that the action is done.
	Message string
	// To opens a page next: one of the panel's, such as "products/12", or a
	// path on this site, such as "/invoices/3".
	To string
}

// Refuse is an action's answer when it won't do what was asked, such as "It has
// already shipped." The person reads the message.
func Refuse(message string) error { return spec.Refusal(message) }

// EachAction runs on one record of T.
type EachAction[T any] struct{ spec spec.Action }

// Each is an action on a record. It is offered on the record, in its row and,
// unless it is [EachAction.Single], for a selection.
func Each[T any](name string, run func(ctx context.Context, record *T, in Input) (Result, error)) EachAction[T] {
	a := EachAction[T]{spec.Action{Name: name, Model: reflect.TypeFor[T]()}}
	if run == nil {
		return a
	}
	a.spec.Run = func(ctx context.Context, record any, values map[string]any) (string, string, error) {
		r, ok := record.(*T)
		if !ok || r == nil {
			return "", "", fmt.Errorf("action: %q was given a %T, not a *%s", name, record, reflect.TypeFor[T]())
		}
		result, err := run(ctx, r, NewInput(values))

		return result.Message, result.To, err
	}

	return a
}

// Spec is the action as the panel reads it.
func (a EachAction[T]) Spec() spec.Action { return copied(a.spec) }

// Label replaces the label made from the name.
func (a EachAction[T]) Label(label string) EachAction[T] {
	a.spec.Label = label

	return a
}

// Icon names the icon beside the label, such as "send".
func (a EachAction[T]) Icon(icon string) EachAction[T] {
	a.spec.Icon = icon

	return a
}

// Danger marks an action that can't be taken back. It asks first.
func (a EachAction[T]) Danger() EachAction[T] {
	a.spec.Danger = true

	return a
}

// Confirm asks this before the action runs.
func (a EachAction[T]) Confirm(question string) EachAction[T] {
	a.spec.Confirm = question

	return a
}

// Form asks for these before the action runs. Read them with [Input.Get].
func (a EachAction[T]) Form(fields ...layout.Node) EachAction[T] {
	a.spec.Form = form(fields)

	return a
}

// Single keeps the action off selections.
func (a EachAction[T]) Single() EachAction[T] {
	a.spec.Single = true

	return a
}

// NoQueue keeps the action off the queue, so that it runs on at most 10,000
// records. Use it for one that reads something only a request has.
func (a EachAction[T]) NoQueue() EachAction[T] {
	a.spec.NoQueue = true

	return a
}

// When says which records the action applies to. It is asked again, on the
// locked record, just before the action runs.
func (a EachAction[T]) When(applies func(record *T) bool) EachAction[T] {
	a.spec.Applies = nil
	if applies != nil {
		a.spec.Applies = func(record any) bool {
			r, ok := record.(*T)

			return ok && r != nil && applies(r)
		}
	}

	return a
}

// Can says who may run the action on a record. A resource with a policy needs
// it.
func (a EachAction[T]) Can[U auth.Authenticatable](ability func(record *T) auth.Ability[U]) EachAction[T] {
	a.spec.Can, a.spec.User = nil, nil
	if ability == nil {
		return a
	}
	a.spec.User = reflect.TypeFor[U]()
	a.spec.Can = func(ctx context.Context, record any) error {
		r, ok := record.(*T)
		if !ok || r == nil {
			return fmt.Errorf("action: the record is a %T, not a *%s", record, reflect.TypeFor[T]())
		}

		return authorize(ctx, ability(r))
	}

	return a
}

// PageAction runs on no record.
type PageAction struct{ spec spec.Action }

// Page is an action of the resource's list, such as "Import prices".
func Page(name string, run func(ctx context.Context, in Input) (Result, error)) PageAction {
	a := PageAction{spec.Action{Name: name, Page: true}}
	if run == nil {
		return a
	}
	a.spec.Run = func(ctx context.Context, _ any, values map[string]any) (string, string, error) {
		result, err := run(ctx, NewInput(values))

		return result.Message, result.To, err
	}

	return a
}

// Spec is the action as the panel reads it.
func (a PageAction) Spec() spec.Action { return copied(a.spec) }

// Label replaces the label made from the name.
func (a PageAction) Label(label string) PageAction {
	a.spec.Label = label

	return a
}

// Icon names the icon beside the label.
func (a PageAction) Icon(icon string) PageAction {
	a.spec.Icon = icon

	return a
}

// Danger marks an action that can't be taken back. It asks first.
func (a PageAction) Danger() PageAction {
	a.spec.Danger = true

	return a
}

// Confirm asks this before the action runs.
func (a PageAction) Confirm(question string) PageAction {
	a.spec.Confirm = question

	return a
}

// Form asks for these before the action runs.
func (a PageAction) Form(fields ...layout.Node) PageAction {
	a.spec.Form = form(fields)

	return a
}

// Can says who may run the action. A resource with a policy needs it.
func (a PageAction) Can[U auth.Authenticatable](ability func() auth.Ability[U]) PageAction {
	a.spec.Can, a.spec.User = nil, nil
	if ability == nil {
		return a
	}
	a.spec.User = reflect.TypeFor[U]()
	a.spec.Can = func(ctx context.Context, _ any) error { return authorize(ctx, ability()) }

	return a
}

func authorize[U auth.Authenticatable](ctx context.Context, check auth.Ability[U]) error {
	if check == nil {
		return auth.Deny("This action is unauthorized.")
	}

	return auth.Authorize(ctx, check)
}

func form(fields []layout.Node) *spec.Node {
	node := layout.Stack(fields...).Node()

	return &node
}

func copied(a spec.Action) spec.Action {
	if a.Form != nil {
		node := a.Form.Clone()
		a.Form = &node
	}

	return a
}

// Input is what the person gave in the action's form.
type Input struct{ values map[string]any }

// NewInput is an Input with these values, for testing an action's function.
func NewInput(values map[string]any) Input { return Input{maps.Clone(values)} }

// Has reports whether the field was filled in.
func (in Input) Has(name string) bool {
	v := reflect.ValueOf(in.values[name])

	return v.IsValid() && (v.Kind() != reflect.Pointer || !v.IsNil())
}

// Get is the field's value, or V's zero value when it was left empty. V is
// string for text, int64 for a number, numeric.Decimal for a decimal, bool for
// a toggle, date.Date, time.Time, the type of a select's options, or the type
// of a relationship's key.
func (in Input) Get[V any](name string) (V, error) {
	var zero V
	value, ok := in.values[name]
	if !ok {
		return zero, in.unknown(name)
	}
	switch v := value.(type) {
	case nil:
		return zero, nil
	case V:
		return v, nil
	case *V:
		if v == nil {
			return zero, nil
		}

		return *v, nil
	}
	t := reflect.TypeOf(value)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return zero, fmt.Errorf("action: the input %q is %s, not %s: read it with Get[%s]", name, article(t), article(reflect.TypeFor[V]()), t)
}

func (in Input) unknown(name string) error {
	names := slices.Sorted(maps.Keys(in.values))
	if near, ok := problems.Closest(name, names); ok {
		return fmt.Errorf("action: there is no input %q: did you mean %q?", name, near)
	}
	switch len(names) {
	case 0:
		return fmt.Errorf("action: there is no input %q: the action has no form", name)
	case 1:
		return fmt.Errorf("action: there is no input %q: the only input is %s", name, names[0])
	}

	return fmt.Errorf("action: there is no input %q: the inputs are %s and %s", name, strings.Join(names[:len(names)-1], ", "), names[len(names)-1])
}

func article(t reflect.Type) string {
	name := t.String()
	if strings.ContainsRune("aeiou", rune(name[0])) {
		return "an " + name
	}

	return "a " + name
}
