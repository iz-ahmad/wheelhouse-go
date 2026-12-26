package wheelhouse

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/str"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/source"
	"github.com/iz-ahmad/wheelhouse-go/internal/writeout"
)

const module = "github.com/iz-ahmad/wheelhouse-go"

var modelName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// makeResource is wheelhouse:make-resource. It adds what is missing and changes
// nothing that exists.
type makeResource[U auth.Authenticatable] struct {
	panel *Panel[U]

	table, form, policy bool
}

func (*makeResource[U]) Name() string { return "wheelhouse:make-resource" }

func (*makeResource[U]) Description() string {
	return "Write a resource for a model, to change what the panel shows"
}

func (*makeResource[U]) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "MODEL", Description: "The model's name, such as Post", Required: true}}
}

func (m *makeResource[U]) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&m.table, "table", false, "Write out the list the panel derived, for editing")
	flags.BoolVar(&m.form, "form", false, "Write out the form the panel derived, for editing")
	flags.BoolVar(&m.policy, "policy", false, "Write a policy that lets nobody in yet")
}

// writing is one run: the application's source, and the files to write.
type writing struct {
	root   *os.Root
	dir    string
	module string

	model, name string // Post, Posts
	// used says the name is a resource the running panel already has.
	used bool
	// of says the running panel manages the model with resource.Of.
	of bool

	files map[string][]byte
	fresh map[string]bool
	notes []string
}

// trimming is a resource.Of, with what Except and Only left out.
type trimming interface {
	Trim() (except, only []string)
}

// refusal is a reason to write nothing.
type refusal string

func (r refusal) Error() string { return string(r) }

func (m *makeResource[U]) Run(ctx context.Context, c *console.Console) error {
	dir := config.From(ctx).App.BasePath
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	w := &writing{root: root, dir: dir, files: map[string][]byte{}, fresh: map[string]bool{}}
	err = m.plan(w, c.Args[0])
	var manual *source.ManualError
	var why refusal
	switch {
	case errors.As(err, &why):
		return fail(c, why.Error())
	case errors.As(err, &manual):
		return fail(c, manual.Error())
	case err != nil:
		return err
	}
	if err := w.write(c); err != nil {
		return err
	}
	for _, note := range w.notes {
		c.Info(note)
	}
	if len(w.files) > 0 {
		c.Info("Restart the application to see it.")
	}

	return nil
}

// plan works out every change before the first file is written.
func (m *makeResource[U]) plan(w *writing, typed string) error {
	if err := w.find(typed); err != nil {
		return err
	}
	own, derived := m.managers(w.model)
	w.of = derived >= 0
	if !w.of && own >= 0 {
		if err := w.use(reflect.TypeOf(m.panel.cfg.Resources[own])); err != nil {
			return err
		}
	}
	if err := w.free(); err != nil {
		return err
	}
	existing, declared, err := source.FindType(w.under("panel"), w.name)
	if err != nil {
		return err
	}
	methods, err := source.Methods(w.under("panel"), w.name)
	if err != nil {
		return err
	}
	list, listed, trimmed, err := w.list()
	if err != nil {
		return err
	}

	managed := own
	if w.of {
		// The running panel knows what was left out, however the list was built.
		managed = derived
		except, only := m.panel.cfg.Resources[derived].(trimming).Trim()
		trimmed = trimmed || len(except)+len(only) > 0
	}
	table, form, policy := m.table || trimmed, m.form || trimmed, m.policy || !m.panel.cfg.AllowAll && !declared
	var code []string
	imports := map[string]source.Import{}
	use := func(names ...string) {
		for _, name := range names {
			imports[name] = source.Import{Path: module + "/" + name}
		}
	}
	for method, asked := range map[string]*bool{"Table": &table, "Form": &form, "Policy": &policy} {
		if *asked && methods[method] {
			*asked = false
			w.notes = append(w.notes, fmt.Sprintf("%s already has %s, so it was left alone.", w.name, method))
		}
	}

	if table || form {
		if managed < 0 {
			return refusal("The panel doesn't have " + w.model + " yet. Run it without --table and --form first.")
		}
		// Screens are built one to a resource, in order.
		screen := m.panel.screens[managed]
		columns, node := screen.Derived()
		if trimmed && (screen.Written.Form || node == nil) && form {
			return refusal("resource.Of[models." + w.model + "]() has Except or Only, and its form has no field left to write. Leave it as it is, or write Form yourself.")
		}
		if table && !screen.Written.Table {
			method, err := writeout.Table(w.name, columns)
			if err != nil {
				return refusal(err.Error())
			}
			code = append(code, method)
			use("column")
		}
		if form && node != nil {
			method, err := writeout.Form(w.name, *node)
			if err != nil {
				return refusal(err.Error())
			}
			code = append(code, method)
			use("field", "layout")
			if screen.CreateOff != "" {
				w.notes = append(w.notes, "Nothing could be created with the derived form, but a written form saves a text it leaves out as empty. Check Form. The reason was "+screen.CreateOff)
			}
		}
	}
	user := reflect.TypeFor[U]()
	if policy {
		code = append(code, fmt.Sprintf("// An operation without an ability is refused to everyone.\nfunc (%s) Policy() policy.Policy {\n\treturn policy.For[%s, models.%s]{\n\t\tAllRecords: true,\n\t}\n}\n",
			w.name, user.String(), w.model))
		use("policy")
		imports["user"] = source.Import{Path: user.PkgPath()}
		w.notes = append(w.notes, "Nobody may use it until you fill in Policy.")
	}
	if trimmed && len(code) > 0 {
		w.notes = append(w.notes, "resource.Of[models."+w.model+"]() had Except or Only, so Table and Form are written out too: a column left out stays out.")
	}

	switch {
	case !declared:
		err = w.create(code, imports)
	case len(code) > 0:
		err = w.extend(existing, code, imports)
	}
	if err != nil {
		return err
	}

	return w.register(list, listed)
}

// managers are where the running panel's resources for a model are: one of the
// application's own type, and a resource.Of. Either is -1 when there is none.
func (m *makeResource[U]) managers(model string) (own, derived int) {
	own, derived = -1, -1
	for i, r := range m.panel.cfg.Resources {
		if r.ModelType().Name() != model {
			continue
		}
		switch t := indirect(reflect.TypeOf(r)); {
		case t.PkgPath() == module+"/resource" && strings.HasPrefix(t.Name(), "Derived["):
			derived = i
		case own < 0 || t.Name() == str.Plural(model):
			own = i
		}
	}

	return own, derived
}

func indirect(t reflect.Type) reflect.Type {
	if t.Kind() == reflect.Pointer {
		return t.Elem()
	}

	return t
}

// use writes into the resource that already manages the model, rather than
// write a second one.
func (w *writing) use(resource reflect.Type) error {
	name := indirect(resource).Name()
	_, declared, err := source.FindType(w.under("panel"), name)
	if err != nil {
		return err
	}
	if !declared {
		return refusal(name + " already manages " + w.model + ", and panel/ doesn't declare it. Change it where it is.")
	}
	if name != w.name {
		w.notes = append(w.notes, name+" already manages "+w.model+", so it was used.")
	}
	w.name, w.used = name, true

	return nil
}

// free refuses a name that panel/ uses for something else.
func (w *writing) free() error {
	if w.used {
		return nil
	}
	file, taken, err := source.Declaring(w.under("panel"), w.name)
	if err != nil || !taken {
		return err
	}
	ours, err := source.Embeds(w.under("panel"), w.name, w.model)
	if err != nil || ours {
		return err
	}

	return refusal("panel/" + path.Base(file) + " already uses the name " + w.name + " for something else. Rename that, or write the resource yourself.")
}

// find reads the module's path and the model's name from the source.
func (w *writing) find(typed string) error {
	name := strings.TrimPrefix(typed, "models.")
	if !modelName.MatchString(name) {
		return refusal("A model's name is one word, such as Post.")
	}
	goMod, err := w.root.ReadFile("go.mod")
	w.module = source.ModulePath(goMod)
	if err != nil || w.module == "" {
		return refusal("Run this where the application's source is.")
	}

	models, err := source.Models(w.under("models"))
	if err != nil || len(models) == 0 {
		return refusal("Run this where the application's source is.")
	}
	var names []string
	for _, model := range models {
		names = append(names, model.Name)
		if strings.EqualFold(model.Name, name) {
			w.model, w.name = model.Name, str.Plural(model.Name)

			return nil
		}
	}
	message := "There is no model named " + name + " in models/."
	if closest, ok := problems.Closest(name, names); ok {
		message += " Did you mean " + closest + "?"
	}

	return refusal(message + " The models are " + strings.Join(names, ", ") + ".")
}

func (w *writing) under(dir string) string { return w.dir + "/" + dir }

// list finds the list of resources, in panel/ and then bootstrap/.
func (w *writing) list() (name string, listed, trimmed bool, err error) {
	for _, dir := range []string{"panel", "bootstrap"} {
		names, err := fs.Glob(w.root.FS(), dir+"/*.go")
		if err != nil {
			return "", false, false, err
		}
		for _, file := range names {
			src, err := w.root.ReadFile(file)
			if err != nil {
				return "", false, false, err
			}
			if calls, found, err := source.Chain(file, src, w.model); err != nil {
				return "", false, false, err
			} else if found {
				return file, true, len(calls) > 0, nil
			}
			if name == "" && !strings.HasSuffix(file, "_test.go") && strings.Contains(string(src), "[]resource.Resource{") {
				name = file
			}
		}
		if name != "" {
			return name, false, false, nil
		}
	}

	return "", false, false, nil
}

// create puts the resource in a file of its own.
func (w *writing) create(code []string, imports map[string]source.Import) error {
	file := "panel/" + fileName(str.Snake(w.name))
	if _, err := w.root.Stat(file); err == nil {
		return refusal(file + " exists and doesn't declare " + w.name + ". Move it, or write the resource yourself.")
	}
	imports["resource"] = source.Import{Path: module + "/resource"}
	imports["models"] = source.Import{Path: w.module + "/models"}

	declaration := fmt.Sprintf("// %s is the panel's resource for models.%s.\ntype %s struct{ resource.Base[models.%s] }\n",
		w.name, w.model, w.name, w.model)
	src := []byte("package panel\n\n" + strings.Join(append([]string{declaration}, code...), "\n"))
	out, err := source.AddImports(file, src, w.module, sorted(imports)...)
	if err != nil {
		return err
	}
	w.files[file], w.fresh[file] = out, true

	return nil
}

// extend adds methods after what a file has.
func (w *writing) extend(found string, code []string, imports map[string]source.Import) error {
	file := "panel/" + path.Base(found)
	src, err := w.root.ReadFile(file)
	if err != nil {
		return err
	}
	out, err := source.Append(file, src, strings.Join(code, "\n"))
	if err != nil {
		return err
	}
	if out, err = source.AddImports(file, out, w.module, sorted(imports)...); err != nil {
		return err
	}
	w.files[file] = out

	return nil
}

// register puts the resource in the list in place of resource.Of.
func (w *writing) register(list string, listed bool) error {
	entry := w.name + "{}"
	if list != "" && path.Dir(list) != "panel" {
		entry = "panel." + entry
	}
	manually := "Add " + entry + " to Config.Resources yourself."
	// Adding beside a resource.Of that isn't in the list's literal would manage
	// the model twice, and stop the application.
	beside := w.of && !listed
	if beside {
		manually = "Put " + entry + " in place of resource.Of[models." + w.model + "]() in Config.Resources yourself."
	}
	switch {
	case w.used:
		return nil
	case list == "":
		w.notes = append(w.notes, manually)

		return nil
	}
	src, ok := w.files[list]
	if !ok {
		var err error
		if src, err = w.root.ReadFile(list); err != nil {
			return err
		}
	}
	var out []byte
	var err error
	if listed {
		out, err = source.ReplaceResource(list, src, w.model, entry)
	} else {
		out, err = source.AddResource(list, src, entry)
	}
	var manual *source.ManualError
	if errors.As(err, &manual) {
		w.notes = append(w.notes, manually)

		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case string(out) == string(src):
		return nil
	case beside:
		w.notes = append(w.notes, manually)

		return nil
	}
	if path.Dir(list) != "panel" {
		if out, err = source.AddImports(list, out, w.module, source.Import{Path: w.module + "/panel"}); err != nil {
			return err
		}
	}
	if out, err = source.DropImport(list, out, w.module+"/models"); err != nil {
		return err
	}
	w.files[list] = out
	if listed {
		w.notes = append(w.notes, fmt.Sprintf("%s replaces resource.Of[models.%s]() in %s.", entry, w.model, list))
	} else {
		w.notes = append(w.notes, fmt.Sprintf("Added %s to the resources in %s.", entry, list))
	}

	return nil
}

func (w *writing) write(c *console.Console) error {
	if len(w.files) == 0 {
		c.Info("Nothing to change.")

		return nil
	}
	if err := w.root.MkdirAll("panel", 0o755); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(w.files)) {
		verb, mode := "Updated ", os.O_WRONLY|os.O_TRUNC
		if w.fresh[name] {
			// Never over a file that appeared meanwhile.
			verb, mode = "Created ", os.O_WRONLY|os.O_CREATE|os.O_EXCL
		}
		file, err := w.root.OpenFile(name, mode, 0o644)
		if err != nil {
			return err
		}
		_, err = file.Write(w.files[name])
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
		c.Success(verb + name)
	}

	return nil
}

// fileName is name.go, unless Go would leave that out of a build, as it does
// app_windows.go outside Windows.
func fileName(name string) string {
	everywhere := build.Default
	everywhere.GOOS, everywhere.GOARCH = "none", "none"
	everywhere.OpenFile = func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package panel\n")), nil
	}
	file := name + ".go"
	if built, err := everywhere.MatchFile(".", file); err != nil || !built || strings.HasSuffix(name, "_test") {
		return name + "_resource.go"
	}

	return file
}

func sorted(imports map[string]source.Import) []source.Import {
	var out []source.Import
	for _, key := range slices.Sorted(maps.Keys(imports)) {
		out = append(out, imports[key])
	}

	return out
}
