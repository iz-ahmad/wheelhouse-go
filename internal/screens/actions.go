package screens

import (
	"fmt"
	"slices"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/internal/icons"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

const (
	mostActions = 20
	mostInputs  = 20
)

// Action is an action of a resource, checked and tied to its model.
type Action struct {
	spec.Action
	// Form is nil for an action that asks for nothing.
	Form *Form
}

type acting interface{ Actions() []action.Action }

// Action finds a resource's action by its name.
func (s *Screen) Action(name string) (Action, bool) {
	at := slices.IndexFunc(s.Actions, func(a Action) bool { return a.Name == name })
	if at < 0 {
		return Action{}, false
	}

	return s.Actions[at], true
}

func (b builder) actions(s *Screen, opts Options, built []*Screen) {
	written, ok := b.resource.(acting)
	if !ok {
		return
	}
	declared := written.Actions()
	if len(declared) > mostActions {
		b.add(fmt.Sprintf("Actions: it has %d actions, and %d is the most.", len(declared), mostActions), "Move some to another resource, or merge them.")
	}
	seen := map[string]bool{}
	for _, one := range declared {
		if isNil(one) {
			b.add("Actions: one of them is nil.", "Remove it.")

			continue
		}
		a := one.Spec()
		switch {
		case !slugPattern.MatchString(a.Name):
			b.add(fmt.Sprintf("Actions: the name %q can't be used in a URL.", a.Name), "Use lowercase words with dashes, such as mark-paid.")
		case a.Name == "delete" || s.Trash && (a.Name == "restore" || a.Name == "force-delete"):
			b.add(fmt.Sprintf("Actions: %q is the panel's own.", a.Name), "Give it another name.")
		case seen[a.Name]:
			b.add(fmt.Sprintf("Actions: two are named %q.", a.Name), "Rename one.")
		}
		seen[a.Name] = true
		b.runs(s, opts, a)

		if a.Label == "" {
			a.Label = words(strings.ReplaceAll(a.Name, "-", "_"))
		}
		in := b
		in.prefix = fmt.Sprintf("Actions: %q: ", a.Name)
		if a.Icon != "" && !slices.Contains(icons.Names(), a.Icon) {
			in.unknownIcon(a.Icon)
		}
		tied := Action{Action: a}
		if a.Form != nil {
			tied.Form = in.actionForm(s, *a.Form, built)
		}
		s.Actions = append(s.Actions, tied)
	}
}

// runs checks what an action runs on and who may run it.
func (b builder) runs(s *Screen, opts Options, a spec.Action) {
	if a.Run == nil {
		b.add(fmt.Sprintf("Actions: %q has no function to run.", a.Name), "Pass one to action.Each or action.Page.")
	}
	if !a.Page {
		if a.Model != b.model.Type {
			b.add(fmt.Sprintf("Actions: %q is for %s, but the resource's model is %s.", a.Name, a.Model, b.model.Type),
				fmt.Sprintf("Give action.Each a function for %s.", b.model.Type))
		}
		if s.Policy != nil && !s.Policy.Has("view") {
			b.add(fmt.Sprintf("Actions: %q needs View, which says which records can be acted on.", a.Name), "Add View to the policy.")
		}
	}
	switch {
	case a.Can == nil && s.Policy != nil:
		b.add(fmt.Sprintf("Actions: %q doesn't say who may run it.", a.Name), fmt.Sprintf("Add Can, such as Can(policies.Update%s).", b.model.Type.Name()))
	case a.Can != nil && a.User != opts.UserType:
		b.add(fmt.Sprintf("Actions: %q is for the user type %s, but the panel signs in %s.", a.Name, a.User, opts.UserType), "")
	}
}
