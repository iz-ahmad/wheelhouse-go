// Package install works out what to change in a new Laravel Go application to
// give it the panel, and writes it.
package install

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/str"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/source"
)

const (
	// Module is the package's own.
	Module = "github.com/iz-ahmad/wheelhouse-go"

	framework = "go.laravel.com"
	bootstrap = "bootstrap/app.go"
	panelFile = "panel/panel.go"
	skillFile = ".agents/skills/wheelhouse/SKILL.md"

	postgres = framework + "/db/postgres"
	sqlite   = framework + "/db/sqlite"

	sqliteURL = "DATABASE_URL=sqlite:storage/database.sqlite"
	ignored   = "/storage/*.sqlite*"

	skillLine = "- `wheelhouse` — The admin panel: resources, lists, forms, policies and its commands."
)

//go:embed skill/SKILL.md
var skill []byte

var errNotApp = errors.New("Run this in a Laravel Go application's root, where go.mod is.") //nolint:staticcheck // Shown to the developer as it is.

// Options is what the developer chose.
type Options struct {
	Models []string // nil means every model
	SQLite bool
	Now    time.Time // names the migration
}

// App is what an application has.
type App struct {
	Module    string // from go.mod
	User      source.Model
	Models    []source.Model
	Installed bool // wheelhouse.New is in bootstrap/
}

// Change is one file to write. What is one line for the reader, without
// contents.
type Change struct {
	Path, What string
	New        bool
	After      []byte
}

// Plan is what an install would do.
type Plan struct {
	Changes []Change
	Notes   []string
}

// Look reads an application.
func Look(dir string) (App, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return App{}, err
	}
	defer func() { _ = root.Close() }()

	gomod, err := root.ReadFile("go.mod")
	app := App{Module: source.ModulePath(gomod)}
	if err != nil || app.Module == "" || !source.Requires(gomod, framework) {
		return App{}, errNotApp
	}

	names, err := fs.Glob(root.FS(), "bootstrap/*.go")
	if err != nil {
		return App{}, err
	}
	var users [][2]string
	for _, name := range names {
		src, err := root.ReadFile(name)
		if err != nil {
			return App{}, err
		}
		if pkg, user, ok := source.SessionUser(src); ok {
			users = append(users, [2]string{pkg, user})
		}
		app.Installed = app.Installed || source.Refers(name, src, Module, "wheelhouse", "New")
	}
	if len(users) != 1 {
		return App{}, errors.New(bootstrap + " has no auth.Session[…] middleware, so nobody can sign in. Set up authentication first: https://go.laravel.com/docs/authentication")
	}

	app.Models, err = source.Models(dir + "/models")
	if err != nil {
		return App{}, fmt.Errorf("wheelhouse: the models in models/ couldn't be read: %w", err)
	}
	at := slices.IndexFunc(app.Models, func(m source.Model) bool { return m.Name == users[0][1] })
	if users[0][0] != "models" || at < 0 {
		return App{}, fmt.Errorf("wheelhouse: the signed-in user is %s.%s, and the installer needs it to be a struct with an ID in models/", users[0][0], users[0][1])
	}
	app.User = app.Models[at]

	return app, nil
}

// planning collects the new contents of files.
type planning struct {
	root *os.Root
	plan Plan

	// kept are notes that only matter when something else changes.
	kept []string
}

// read is a file as planned so far, or as it is. ok is false when there is none.
func (p *planning) read(name string) (content []byte, ok bool, err error) {
	for _, c := range p.plan.Changes {
		if c.Path == name {
			return c.After, true, nil
		}
	}
	content, err = p.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}

	return content, err == nil, err
}

// set plans a file's content, unless it has it already.
func (p *planning) set(name, what string, content []byte) error {
	before, exists, err := p.read(name)
	if err != nil || exists && string(before) == string(content) {
		return err
	}
	for i, c := range p.plan.Changes {
		if c.Path == name {
			p.plan.Changes[i].After = content
			p.plan.Changes[i].What += ", " + what

			return nil
		}
	}
	p.plan.Changes = append(p.plan.Changes, Change{Path: name, What: what, New: !exists, After: content})

	return nil
}

// Prepare works out every change. Nothing is written.
func Prepare(dir string, app App, o Options) (Plan, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Plan{}, err
	}
	defer func() { _ = root.Close() }()

	p := &planning{root: root}
	models, err := chosen(app, o.Models)
	if err != nil {
		return Plan{}, err
	}
	for _, step := range []func() error{
		func() error { return p.panel(app, models, o.Now) },
		func() error { return p.register(app) },
		p.skill,
		func() error {
			if !o.SQLite {
				return nil
			}

			return p.sqlite(app)
		},
	} {
		if err := step(); err != nil {
			return Plan{}, err
		}
	}

	switch {
	case len(p.plan.Changes) > 0:
		p.plan.Notes = append(p.plan.Notes, p.kept...)
	case app.Installed:
		p.plan.Notes = append(p.plan.Notes, "Wheelhouse is already installed.")
	}

	return p.plan, nil
}

func chosen(app App, names []string) ([]source.Model, error) {
	if names == nil {
		return app.Models, nil
	}
	var all []string
	for _, m := range app.Models {
		all = append(all, m.Name)
	}
	picked := map[string]bool{}
	for _, name := range names {
		at := slices.IndexFunc(all, func(known string) bool { return strings.EqualFold(known, name) })
		if at < 0 {
			message := "There is no model named " + name + " in models/."
			if closest, ok := problems.Closest(name, all); ok {
				message += " Did you mean " + closest + "?"
			}

			return nil, errors.New(message)
		}
		picked[all[at]] = true
	}

	return slices.DeleteFunc(slices.Clone(app.Models), func(m source.Model) bool { return !picked[m.Name] }), nil
}

// panel writes panel/panel.go, and the user's flag that it asks for.
func (p *planning) panel(app App, models []source.Model, now time.Time) error {
	_, exists, err := p.read(panelFile)
	if err != nil {
		return err
	}
	if exists {
		p.kept = append(p.kept, panelFile+" exists, so it's kept.")

		return nil
	}
	flag, err := p.flag(app, now)
	if err != nil {
		return err
	}

	var list strings.Builder
	for _, m := range models {
		fmt.Fprintf(&list, "resource.Of[models.%s](),\n", m.Name)
	}
	code := strings.NewReplacer("{user}", app.User.Name, "{flag}", flag, "{module}", app.Module, "{wheelhouse}", Module, "{resources}\n", list.String()).Replace(`// Package panel sets up the admin panel.
package panel

import (
	"context"

	"go.laravel.com/auth"

	wheelhouse "{wheelhouse}"
	"{wheelhouse}/resource"

	"{module}/models"
)

// Configure says who may use the panel and what it shows.
func Configure(cfg *wheelhouse.Config[models.{user}]) {
	cfg.CanAccess = func(_ context.Context, user *models.{user}) error {
		return auth.Allow(user.{flag})
	}
	cfg.Grant = func(user *models.{user}) { user.{flag} = true }

	// Whoever may open the panel may do everything with a resource that has no
	// policy.
	cfg.AllowAll = true
	cfg.Resources = []resource.Resource{
{resources}
	}
}
`)
	formatted, err := source.Format(panelFile, []byte(code))
	if err != nil {
		return err
	}

	return p.set(panelFile, "say who may use the panel and what it shows", formatted)
}

// flag is the bool field of the user that lets them in, adding IsAdmin and its
// migration when there is none.
func (p *planning) flag(app App, now time.Time) (string, error) {
	name := "models/" + path.Base(app.User.File)
	src, _, err := p.read(name)
	if err != nil {
		return "", err
	}
	fields, err := source.Fields(src, app.User.Name)
	if err != nil {
		return "", err
	}
	for _, flag := range []string{"IsAdmin", "Admin"} {
		if fields[flag] == "bool" {
			return flag, nil
		}
	}
	methods, err := source.Methods(p.root.Name()+"/models", app.User.Name)
	if err != nil {
		return "", err
	}
	if _, taken := fields["IsAdmin"]; taken || methods["IsAdmin"] {
		return "", fmt.Errorf("wheelhouse: models.%s already has IsAdmin, which isn't a bool field. Rename it, or write %s yourself", app.User.Name, panelFile)
	}

	table := app.User.Table
	if table == "" {
		table = str.Plural(str.Snake(app.User.Name))
	}
	const column = `t.Boolean("is_admin").Default(false)`
	if app.User.Computed || !identifier.MatchString(table) {
		return "", &source.ManualError{File: name, Why: "the table of " + app.User.Name + " isn't a plain name",
			Lines: "A field IsAdmin bool `json:\"-\"`, and a migration of its table with " + column}
	}

	field, err := source.AddField(name, src, app.User.Name, "IsAdmin bool `json:\"-\" db:\",default\"`")
	if err != nil {
		return "", err
	}
	if err := p.set(name, "add IsAdmin to "+app.User.Name, field); err != nil {
		return "", err
	}

	migration := now.UTC().Format("2006_01_02_150405") + "_add_is_admin_to_" + table + "_table"
	run := "addIsAdminTo" + str.Studly(table) + "Table"
	code := fmt.Sprintf("package migrations\n\nimport (\n\t\"context\"\n\n\t\"go.laravel.com/schema\"\n)\n\nfunc %s(ctx context.Context) error {\n\treturn schema.Alter(ctx, %q, func(t *schema.Blueprint) {\n\t\t%s\n\t})\n}\n",
		run, table, column)
	if err := p.set("database/migrations/"+migration+".go", "add the column "+table+".is_admin", []byte(code)); err != nil {
		return "", err
	}

	const list = "database/migrations/migrations.go"
	entry := fmt.Sprintf("{Name: %q, Run: %s}", migration, run)
	all, exists, err := p.read(list)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", &source.ManualError{File: list, Why: "there is no such file", Lines: entry + ","}
	}
	out, err := source.AddToAll(list, all, entry)
	if err != nil {
		return "", err
	}

	return "IsAdmin", p.set(list, "list the migration", out)
}

var identifier = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// register adds the panel to the application's packages.
func (p *planning) register(app App) error {
	if app.Installed {
		return nil
	}
	const entry = "wheelhouse.New(panel.Configure)"
	imports := []source.Import{{Name: "wheelhouse", Path: Module}, {Path: app.Module + "/panel"}}
	lines := "Packages: []laravel.Package{" + entry + "},\n\nand import:\n\n" +
		"wheelhouse \"" + Module + "\"\n\"" + app.Module + "/panel\""

	src, exists, err := p.read(bootstrap)
	if err != nil {
		return err
	}
	if !exists {
		return &source.ManualError{File: bootstrap, Why: "there is no such file", Lines: lines}
	}
	out, err := source.AddPackage(bootstrap, src, entry)
	if err == nil {
		out, err = source.AddImports(bootstrap, out, app.Module, imports...)
	}
	var manual *source.ManualError
	if errors.As(err, &manual) {
		manual.Lines = lines
	}
	if err != nil {
		return err
	}

	return p.set(bootstrap, "add the panel", out)
}

// skill tells coding agents how to work on the panel.
func (p *planning) skill() error {
	_, exists, err := p.read(skillFile)
	if err != nil {
		return err
	}
	if exists {
		p.kept = append(p.kept, skillFile+" exists, so it's kept.")
	} else if err := p.set(skillFile, "add the wheelhouse skill for coding agents", skill); err != nil {
		return err
	}

	guide, exists, err := p.read("AGENTS.md")
	if err != nil || !exists {
		return err
	}
	out, ok := underSkills(string(guide))
	if !ok {
		return nil
	}

	return p.set("AGENTS.md", "list the skill", []byte(out))
}

// underSkills adds the skill's line to the list under "## Skills".
func underSkills(guide string) (string, bool) {
	if strings.Contains(guide, "`wheelhouse`") {
		return "", false
	}
	end := lineEnd(guide)
	lines := strings.Split(guide, end)
	heading := slices.Index(lines, "## Skills")
	if heading < 0 {
		return "", false
	}
	after := heading
	for i := heading + 1; i < len(lines) && !strings.HasPrefix(lines[i], "## "); i++ {
		if strings.HasPrefix(lines[i], "- ") {
			after = i
		}
	}
	added := []string{skillLine}
	if after == heading {
		added = []string{"", skillLine}
	}

	return strings.Join(slices.Insert(lines, after+1, added...), end), true
}

var databaseLine = regexp.MustCompile(`(?m)^DATABASE_URL=[^\r\n]*`)

// sqlite puts SQLite in place of the PostgreSQL an application starts with.
func (p *planning) sqlite(app App) error {
	src, exists, err := p.read(bootstrap)
	if err != nil {
		return err
	}
	if !exists || !strings.Contains(string(src), `"`+sqlite+`"`) {
		var swapped bool
		var out []byte
		if exists {
			if out, swapped, err = source.SwapDriver(bootstrap, src, app.Module, postgres, sqlite); err != nil {
				return err
			}
		}
		if !swapped {
			p.plan.Notes = append(p.plan.Notes, "The application doesn't use PostgreSQL, so its database is left as it is.")

			return nil
		}
		if err := p.set(bootstrap, "use SQLite", out); err != nil {
			return err
		}
	}

	for _, name := range []string{".env", ".env.example"} {
		env, exists, err := p.read(name)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if err := p.set(name, "set DATABASE_URL to SQLite", []byte(useSQLite(string(env)))); err != nil {
			return err
		}
	}

	ignore, _, err := p.read(".gitignore")
	if err != nil {
		return err
	}
	end := lineEnd(string(ignore))
	if slices.Contains(strings.Split(string(ignore), end), ignored) {
		return nil
	}
	if len(ignore) > 0 && !strings.HasSuffix(string(ignore), "\n") {
		ignore = append(ignore, end...)
	}

	return p.set(".gitignore", "ignore the SQLite database", append(ignore, ignored+end...))
}

// useSQLite keeps the old DATABASE_URL as a comment above the new one.
func useSQLite(env string) string {
	old := databaseLine.FindString(env)
	switch {
	case strings.HasPrefix(old, "DATABASE_URL=sqlite:"):
		return env
	case old == "":
		end := lineEnd(env)
		if env != "" && !strings.HasSuffix(env, "\n") {
			env += end
		}

		return env + sqliteURL + end
	}

	return strings.Replace(env, old, "# "+old+lineEnd(env)+sqliteURL, 1)
}

func lineEnd(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}

	return "\n"
}

// Write writes the changes. A path that leads out of dir is refused.
func (p Plan) Write(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	for _, c := range p.Changes {
		if err := root.MkdirAll(path.Dir(c.Path), 0o755); err != nil {
			return fmt.Errorf("wheelhouse: %s: %w", c.Path, err)
		}
		flags := os.O_WRONLY | os.O_TRUNC
		if c.New {
			// Never over a file that appeared meanwhile.
			flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
		}
		file, err := root.OpenFile(c.Path, flags, 0o644)
		if err != nil {
			return fmt.Errorf("wheelhouse: %s: %w", c.Path, err)
		}
		_, err = file.Write(c.After)
		if err := errors.Join(err, file.Close()); err != nil {
			return fmt.Errorf("wheelhouse: %s: %w", c.Path, err)
		}
	}

	return nil
}
