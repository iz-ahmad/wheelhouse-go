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
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// Screen is one resource, checked and ready to serve. It doesn't change after
// startup.
type Screen struct {
	Slug, Label, Icon, Group string
	Count, NoBulkDelete      bool
	// Total says how the records are counted, and Paging how they are paged.
	Total  resource.Total
	Paging resource.Paging
	// Trash says deleting moves a record to the trash. Source leaves out what
	// is there.
	Trash bool
	// Sort is a column's name, with "-" in front for descending.
	Sort    string
	Columns []Column
	Model   *meta.Model
	Source  records.Source
	// Policy is nil for a resource opened by AllowAll.
	Policy policy.Policy
	// Singular names one record.
	Singular string
	NoDrafts bool
	// Filters are what the list can be narrowed by, and Tabs the views above it.
	Filters []Filter
	// Conditions are the fields of the advanced filter.
	Conditions []Condition
	Tabs       []tab.Tab
	// Form is nil for a resource with no form.
	Form *Form
	// Detail is nil for a resource whose records open on the form.
	Detail *Detail
	// Actions are what can be done with the records, as the resource lists them.
	Actions []Action
	// Tables are the related records on a record's page.
	Tables []Table
	// pages are every resource's slug, and all their screens.
	pages []string
	all   []*Screen
	// CreateOff is why nothing can be created, or empty.
	CreateOff string
	// Written says which screens the resource wrote, rather than leaving them
	// to be derived.
	Written struct{ Table, Form bool }
	// What was derived, as a written method would say it.
	derivedTable []spec.Column
	derivedForm  *spec.Node

	allowAll bool
	// Engine is "meilisearch", "typesense" or "" for our own search.
	Engine         string
	NoGlobalSearch bool
}

// Catalog is what the test kit may ask an application's panel.
type Catalog struct {
	// Slugs are every resource's, and Searched those the palette looks in.
	Slugs, Searched []string
	// Actions are by resource slug.
	Actions map[string]ActionNames
}

// ActionNames are a resource's actions, by what they run on.
type ActionNames struct{ Records, Pages []string }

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
	// Reach is set too when the relationship keeps its key on the related
	// side, not in a column of the listed record.
	Reach *meta.Link
	// Related is the first resource of the related model, if there is one.
	Related *Screen
	// TypeColumn and Morph are set for a column that names a morph_to
	// relationship's record, whose key Field holds.
	TypeColumn *meta.Column
	Morph      []Target
	// Edits is the form field that changes the value, or empty when the list
	// can't.
	Edits string
}

// Derived returns the table and form that were derived, after Except and Only
// and before labels were filled in. Each is nil when the resource wrote it, and
// form also when there is no field to fill in.
func (s *Screen) Derived() (table []spec.Column, form *spec.Node) {
	if s.derivedForm != nil {
		root := s.derivedForm.Clone()
		form = &root
	}

	return slices.Clone(s.derivedTable), form
}

// Omission is a column no derived screen shows.
type Omission struct{ Column, Why string }

// LeftOut names the columns that are never derived, and why.
func (s *Screen) LeftOut() []Omission {
	var out []Omission
	for _, c := range s.Model.Columns {
		why := ""
		switch {
		case c.Secret:
			why = "secret"
		case c.Hidden:
			why = `json:"-"`
		case c.Family == meta.Other && c.Name != s.Model.Key.Name:
			why = "unsupported type"
		default:
			continue
		}
		out = append(out, Omission{Column: c.Name, Why: why})
	}

	return out
}

// Options is what the panel's settings say about every resource.
type Options struct {
	UserType reflect.Type
	AllowAll bool
	// SearchEngine is the application's config.Search.Engine.
	SearchEngine string
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Paths the panel keeps for itself.
var reserved = []string{"api", "assets", "exports", "login", "logout", "pages", "profile", "settings", "tasks"}

// Build checks the resources and returns their screens, adding everything
// that is wrong to found.
func Build(resources []resource.Resource, opts Options, found *problems.List) []*Screen {
	var built []*Screen
	var builders []builder
	slugs := map[string]string{}

	for i, r := range resources {
		where := fmt.Sprintf("Config.Resources[%d]", i)
		if isNil(r) {
			found.Add(where, "the resource is nil.", "Remove it, or set it to a resource.")
			continue
		}
		name := nameOf(r)
		where += " (" + name + ")"
		if nilEmbed(r) {
			found.Add(where, "it embeds a resource through a nil pointer.", "Embed resource.Base by value, not *resource.Base.")
			continue
		}

		model, err := meta.Of(r.ModelType())
		if err != nil {
			found.Add(where, reason(err)+".", "Fix the model's struct.")
			continue
		}

		b := builder{resource: r, model: model, where: where, found: found, reported: map[string]bool{}}
		b.checkEmbedding()
		b.checkMethods()

		s := b.screen()
		b.engine(s, opts.SearchEngine)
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
		builders = append(builders, b)
	}

	for i, b := range builders {
		built[i].dropTargetless(built)
		b.relate("Table", built[i].Columns, built)
	}
	// After the loop above, because a picker needs the related screen.
	for i, b := range builders {
		b.filters(built[i], built)
		b.advanced(built[i], built)
		b.tabs(built[i])
		b.form(built[i], built)
		b.edits(built[i], "Table", built[i].Columns, true)
		b.detail(built[i], built)
		b.actions(built[i], opts, built)
	}
	for i, b := range builders {
		b.tables(built[i], built, builders)
	}
	pages := make([]string, len(built))
	for i, s := range built {
		pages[i] = s.Slug
	}
	for _, s := range built {
		s.pages, s.all = pages, built
	}

	return built
}

// dropTargetless takes the derived columns of morph_to relationships that no
// resource is a target of out of the table: there would be nothing to show.
func (s *Screen) dropTargetless(built []*Screen) {
	if s.Written.Table {
		return
	}
	empty := func(name string) bool {
		r, ok := s.Model.Relation(name)

		return ok && r.Kind == meta.MorphTo && len(targets(r.Related, built)) == 0
	}
	s.Columns = slices.DeleteFunc(s.Columns, func(c Column) bool { return empty(c.Name) })
	s.derivedTable = slices.DeleteFunc(s.derivedTable, func(c spec.Column) bool { return empty(c.Name) })
}

// relate finds whose rules show each related column.
func (b builder) relate(source string, columns []Column, built []*Screen) {
	for i, c := range columns {
		if c.Relation == nil {
			continue
		}
		if c.TypeColumn != nil {
			columns[i].Morph, _ = b.morphTargets(source, fmt.Sprintf("column.Text(%q)", c.Name), *c.Relation, built)
			continue
		}
		// The first resource of the model decides who sees its names.
		at := slices.IndexFunc(built, func(other *Screen) bool { return other.Model.Type == c.Relation.Related })
		if at >= 0 {
			columns[i].Related = built[at]
			continue
		}
		if c.Reach != nil {
			b.add(fmt.Sprintf("%s: %q is a %s relationship, and %s has no resource, so no policy could apply.",
				source, c.Name, c.Relation.Kind, c.Relation.Related),
				"Add one to Config.Resources.")
			continue
		}
		related, err := meta.Of(c.Relation.Related)
		if err != nil {
			continue
		}
		if at := slices.IndexFunc(built, func(other *Screen) bool { return other.Model.Table == related.Table }); at >= 0 {
			b.add(fmt.Sprintf("%s: %q reads the %s table as %s, but its resource is %s, whose policy couldn't apply.",
				source, c.Name, related.Table, related.Type, built[at].Model.Type),
				fmt.Sprintf("Point the relationship at %s.", built[at].Model.Type))
		}
	}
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

// MayView, MayUpdate and MayDelete are MayViewAny's for one record, a pointer
// to the model.
func (s *Screen) MayView(ctx context.Context, record any) error {
	if s.Policy != nil {
		return s.Policy.MayView(ctx, record)
	}

	return s.open()
}

func (s *Screen) MayUpdate(ctx context.Context, record any) error {
	if s.Policy != nil {
		return s.Policy.MayUpdate(ctx, record)
	}

	return s.open()
}

func (s *Screen) MayDelete(ctx context.Context, record any) error {
	if s.Policy != nil {
		return s.Policy.MayDelete(ctx, record)
	}

	return s.open()
}

// MayRestore reports whether the user may take a record out of the trash.
func (s *Screen) MayRestore(ctx context.Context, record any) error {
	if s.Policy != nil {
		return s.Policy.MayRestore(ctx, record)
	}

	return s.open()
}

// MayForceDelete reports whether the user may delete a trashed record for good.
func (s *Screen) MayForceDelete(ctx context.Context, record any) error {
	if s.Policy != nil {
		return s.Policy.MayForceDelete(ctx, record)
	}

	return s.open()
}

// Can says whether anyone may do the operation: "delete", "restore" or
// "forceDelete".
func (s *Screen) Can(operation string) bool {
	return s.Policy == nil || s.Policy.Has(operation)
}

// CreateWarning is CreateOff for a resource that would otherwise create.
func (s *Screen) CreateWarning() string {
	if s.Policy != nil && !s.Policy.Has("create") {
		return ""
	}

	return s.CreateOff
}

// MayCreate also refuses a resource whose form can't make a whole record.
func (s *Screen) MayCreate(ctx context.Context) error {
	switch {
	case s.CreateOff != "":
		return auth.Deny("Records can't be created here.")
	case s.Policy != nil:
		return s.Policy.MayCreate(ctx)
	default:
		return s.open()
	}
}

func (s *Screen) open() error {
	if s.allowAll {
		return nil
	}

	return auth.Deny("This action is unauthorized.")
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
	// Methods already reported as never called.
	reported map[string]bool
	// What is being checked, put before each problem.
	prefix string
}

func (b builder) add(what, fix string) {
	b.found.Add(b.where, b.prefix+what, fix)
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
		{"Form", "layout.Node", reflect.TypeFor[formed]()},
		{"Detail", "layout.Node", reflect.TypeFor[detailed]()},
		{"Policy", "policy.Policy", reflect.TypeFor[guarded]()},
		{"Filters", "[]filter.Filter", reflect.TypeFor[filtering]()},
		{"Tabs", "[]tab.Tab", reflect.TypeFor[tabbing]()},
		{"Actions", "[]action.Action", reflect.TypeFor[acting]()},
		{"Relations", "[]relation.Relation", reflect.TypeFor[relating]()},
	} {
		if t.Implements(method.wanted) {
			continue
		}
		bare := t
		if bare.Kind() == reflect.Pointer {
			bare = bare.Elem()
		}
		_, own := reflect.PointerTo(bare).MethodByName(method.name)
		if !own && embedded(bare, method.name) {
			b.reported[method.name] = true
			b.add(method.name+" comes from more than one embedded type, so Go calls neither.",
				fmt.Sprintf("Write: func (%s) %s() %s", bare.Name(), method.name, method.returns))
		} else if _, has := t.MethodByName(method.name); has {
			b.add(method.name+" has the wrong signature, so it is never called.",
				fmt.Sprintf("Write: func (%s) %s() %s", bare.Name(), method.name, method.returns))
		} else if _, has := reflect.PointerTo(bare).MethodByName(method.name); has {
			b.add(fmt.Sprintf("%s is on *%s, but the resource is a %s.", method.name, bare.Name(), bare.Name()),
				fmt.Sprintf("Change its receiver to (%s).", bare.Name()))
		}
	}
}

// A named type around Of loses its own methods as soon as Except or Only
// returns the plain resource.
func (b builder) checkEmbedding() {
	t := reflect.TypeOf(b.resource)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || isDerived(t) {
		return
	}
	for i := range t.NumField() {
		if field := t.Field(i); field.Anonymous && isDerived(field.Type) {
			b.add("it embeds resource.Derived, whose Except and Only drop your methods.",
				fmt.Sprintf("Embed resource.Base[%s] instead.", b.model.Type))
		}
	}
}

// Whether a type embedded in t, at any depth, has a method of this name.
func embedded(t reflect.Type, name string) bool {
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := range t.NumField() {
		field := t.Field(i)
		if !field.Anonymous {
			continue
		}
		inner := field.Type
		if inner.Kind() == reflect.Pointer {
			inner = inner.Elem()
		}
		if _, has := reflect.PointerTo(inner).MethodByName(name); has || embedded(inner, name) {
			return true
		}
	}

	return false
}

type described interface{ Meta() resource.Meta }

type guarded interface{ Policy() policy.Policy }

type trimmed interface {
	Trim() (except, only []string)
}

func (b builder) policy(opts Options) policy.Policy {
	declared, has := b.resource.(guarded)
	if !has {
		// A Policy method that is never called is already reported.
		_, misspelled := reflect.PointerTo(reflect.TypeOf(b.resource)).MethodByName("Policy")
		if _, direct := reflect.TypeOf(b.resource).MethodByName("Policy"); !opts.AllowAll && !direct && !misspelled && !b.reported["Policy"] {
			b.add("it has no policy, so nobody could use it.",
				"Add Policy, or set Config.AllowAll to let everyone who may open the panel use it.")
		}

		return nil
	}

	p := declared.Policy()
	if isNil(p) {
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

// Whether t is resource.Derived itself.
func isDerived(t reflect.Type) bool {
	return t.PkgPath() == reflect.TypeFor[resource.Meta]().PkgPath() && strings.HasPrefix(t.Name(), "Derived[")
}

func nameOf(r resource.Resource) string {
	if isDerived(reflect.TypeOf(r)) {
		return "resource.Of[" + r.ModelType().String() + "]"
	}

	return fmt.Sprintf("%T", r)
}

func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)

	return v.Kind() == reflect.Pointer && v.IsNil()
}

// Calling a method through a nil embedded resource panics.
func nilEmbed(r resource.Resource) bool {
	v := reflect.ValueOf(r)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return false
	}
	for i := range v.NumField() {
		field := v.Type().Field(i)
		if field.Anonymous && field.Type.Kind() == reflect.Pointer && v.Field(i).IsNil() &&
			field.Type.Implements(reflect.TypeFor[resource.Resource]()) {
			return true
		}
	}

	return false
}
