// Package screens turns resources into the screens the panel serves: it reads
// each model, applies what the resource says, and reports every mistake at
// startup.
package screens

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// Screen is one resource, checked and ready to serve. It doesn't change after
// startup.
type Screen struct {
	Slug, Label, Icon, Group string
	Count, SkipTotal         bool
	// Sort is a column's name, with "-" in front for descending.
	Sort    string
	Columns []Column
	Model   *meta.Model
	Source  records.Source
	// Policy is nil for a resource opened by AllowAll.
	Policy policy.Policy

	allowAll bool
}

// Column is a column of a list, tied to the model's fields.
type Column struct {
	spec.Column
	// Field holds the value: the amount, for money, and the related model's
	// column for a related one.
	Field meta.Column
	// Currency is set for a money struct.
	Currency *meta.Column
	// Relation is set for a related column, such as "author.name".
	Relation *meta.Relation
	// Related is the first resource of the related model, if there is one.
	Related *Screen
}

// Options is what the panel's settings say about every resource.
type Options struct {
	UserType reflect.Type
	AllowAll bool
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Paths the panel keeps for itself.
var reserved = []string{"api", "assets", "login", "logout", "pages", "profile", "settings"}

// Build checks the resources and returns their screens, adding everything
// that is wrong to found.
func Build(resources []resource.Resource, opts Options, found *problems.List) []*Screen {
	var built []*Screen
	slugs := map[string]string{}

	for i, r := range resources {
		where := fmt.Sprintf("Config.Resources[%d]", i)
		if isNil(r) {
			found.Add(where, "the resource is nil.", "Remove it, or set it to a resource.")
			continue
		}
		name := nameOf(r)
		where += " (" + name + ")"

		model, err := meta.Of(r.ModelType())
		if err != nil {
			found.Add(where, reason(err)+".", "Fix the model's struct.")
			continue
		}

		b := builder{resource: r, model: model, where: where, found: found}
		b.checkMethods()

		s := b.screen()
		switch first, taken := slugs[s.Slug]; {
		case slices.Contains(reserved, s.Slug):
			b.add(fmt.Sprintf("the slug %q is the panel's own.", s.Slug), "Set another in Meta.")
		case !slugPattern.MatchString(s.Slug):
			b.add(fmt.Sprintf("the slug %q can't be used in a URL.", s.Slug),
				"Use lowercase letters, digits and single dashes, such as blog-posts.")
		case taken:
			b.add(fmt.Sprintf("the slug %q is already used by %s.", s.Slug, first),
				"Give each resource a slug of its own.")
		default:
			slugs[s.Slug] = name
		}

		s.Policy = b.policy(opts)
		s.allowAll = opts.AllowAll
		built = append(built, s)
	}

	for _, s := range built {
		for i, c := range s.Columns {
			if c.Relation == nil {
				continue
			}
			at := slices.IndexFunc(built, func(other *Screen) bool { return other.Model.Type == c.Relation.Related })
			if at >= 0 {
				s.Columns[i].Related = built[at]
			}
		}
	}

	return built
}

// MayViewAny returns nil, a *auth.Denial, or why it couldn't be decided.
func (s *Screen) MayViewAny(ctx context.Context) error {
	switch {
	case s.Policy != nil:
		return s.Policy.MayViewAny(ctx)
	case s.allowAll:
		return nil
	default:
		return auth.Deny("This action is unauthorized.")
	}
}

// Visible is which of the resource's records the user in ctx may see.
func (s *Screen) Visible(ctx context.Context) records.Scope {
	switch {
	case s.Policy != nil:
		return s.Policy.Visible(ctx)
	case s.allowAll:
		return records.Everything
	default:
		return nil
	}
}

type builder struct {
	resource resource.Resource
	model    *meta.Model
	where    string
	found    *problems.List
}

func (b builder) add(what, fix string) {
	b.found.Add(b.where, what, fix)
}

// A method with the right name and the wrong shape compiles and is never
// called, which looks like the panel ignoring it.
func (b builder) checkMethods() {
	t := reflect.TypeOf(b.resource)
	for _, method := range []struct {
		name, returns string
		wanted        reflect.Type
	}{
		{"Meta", "resource.Meta", reflect.TypeFor[described]()},
		{"Table", "[]column.Column", reflect.TypeFor[tabled]()},
		{"Policy", "policy.Policy", reflect.TypeFor[guarded]()},
	} {
		if t.Implements(method.wanted) {
			continue
		}
		bare := t
		if bare.Kind() == reflect.Pointer {
			bare = bare.Elem()
		}
		if _, has := t.MethodByName(method.name); has {
			b.add(method.name+" has the wrong signature, so it is never called.",
				fmt.Sprintf("Write: func (%s) %s() %s", bare.Name(), method.name, method.returns))
		} else if _, has := reflect.PointerTo(bare).MethodByName(method.name); has {
			b.add(fmt.Sprintf("%s is on *%s, but the resource is a %s.", method.name, bare.Name(), bare.Name()),
				fmt.Sprintf("Change its receiver to (%s).", bare.Name()))
		}
	}
}

type described interface{ Meta() resource.Meta }

type guarded interface{ Policy() policy.Policy }

type trimmed interface {
	Trim() (except, only []string)
}

func (b builder) policy(opts Options) policy.Policy {
	declared, has := b.resource.(guarded)
	if !has {
		// A Policy method of the wrong shape is already reported.
		_, misspelled := reflect.PointerTo(reflect.TypeOf(b.resource)).MethodByName("Policy")
		if _, direct := reflect.TypeOf(b.resource).MethodByName("Policy"); !opts.AllowAll && !direct && !misspelled {
			b.add("it has no policy, so nobody could use it.",
				"Add Policy, or set Config.AllowAll to let everyone who may open the panel use it.")
		}

		return nil
	}

	p := declared.Policy()
	if p == nil {
		b.add("Policy returns nil.", "Return a policy, or remove the method.")

		return nil
	}

	use := fmt.Sprintf("Use policy.For[%s, %s].", opts.UserType, b.model.Type)
	switch {
	case p.ModelType() != b.model.Type:
		b.add(fmt.Sprintf("Policy is for %s, but the resource's model is %s.", p.ModelType(), b.model.Type), use)
	case p.UserType() != opts.UserType:
		b.add(fmt.Sprintf("Policy is for the user type %s, but the panel signs in %s.", p.UserType(), opts.UserType), use)
	}
	for _, problem := range p.Problems() {
		b.add("Policy: "+problem+".", "")
	}

	return p
}

// The developer needs the reason, not which package found it.
func reason(err error) string {
	return strings.TrimPrefix(strings.TrimPrefix(err.Error(), "meta: "), "model: ")
}

func nameOf(r resource.Resource) string {
	t := reflect.TypeOf(r)
	if t.PkgPath() == reflect.TypeFor[resource.Meta]().PkgPath() && strings.HasPrefix(t.Name(), "Derived[") {
		return "resource.Of[" + r.ModelType().String() + "]"
	}

	return fmt.Sprintf("%T", r)
}

func isNil(r resource.Resource) bool {
	if r == nil {
		return true
	}
	v := reflect.ValueOf(r)

	return v.Kind() == reflect.Pointer && v.IsNil()
}
