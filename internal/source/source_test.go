package source_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/source"
)

type edit func(src []byte) ([]byte, error)

const entry = "wheelhouse.New(panel.Configure)"

func packages(src []byte) ([]byte, error) { return source.AddPackage("bootstrap/app.go", src, entry) }

func imports(add ...source.Import) edit {
	return func(src []byte) ([]byte, error) { return source.AddImports("bootstrap/app.go", src, "app", add...) }
}

var cases = map[string]struct {
	in, want string
	edit     edit
}{
	"packages: none yet":        {"packages_missing", "packages_missing", packages},
	"packages: an empty list":   {"packages_empty", "packages_empty", packages},
	"packages: one on one line": {"packages_one_line", "packages_one_line", packages},
	"packages: with a comment":  {"packages_comment", "packages_comment", packages},
	"imports: their groups": {"imports", "imports", imports(
		source.Import{Name: "wheelhouse", Path: "github.com/iz-ahmad/wheelhouse-go"},
		source.Import{Path: "app/panel"},
		source.Import{Path: "go.laravel.com/db/sqlite"},
		source.Import{Path: "go.laravel.com/auth"},
	)},
	"imports: a single one": {"imports_single", "imports_single", imports(source.Import{Path: "app/models"})},
	"a field": {"field", "field", func(src []byte) ([]byte, error) {
		return source.AddField("models/user.go", src, "User", "IsAdmin bool `json:\"-\"`")
	}},
	"a resource": {"resource", "resource_add", func(src []byte) ([]byte, error) {
		return source.AddResource("panel/panel.go", src, "Posts{}")
	}},
	"a resource in place of Of": {"resource", "resource_replace", func(src []byte) ([]byte, error) {
		return source.ReplaceResource("panel/panel.go", src, "Post", "Posts{}")
	}},
	"a migration": {"all", "all", func(src []byte) ([]byte, error) {
		return source.AddToAll("database/migrations/migrations.go", src, "addIsAdminToUsersTable")
	}},
}

func read(t *testing.T, name string) string {
	t.Helper()

	data, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func apply(t *testing.T, change edit, src string) string {
	t.Helper()

	out, err := change([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

func TestEditing(t *testing.T) {
	t.Parallel()

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := apply(t, test.edit, read(t, test.in+".in.go"))
			if want := read(t, test.want+".want.go"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
			if again := apply(t, test.edit, got); again != got {
				t.Errorf("editing twice changed:\n%s", again)
			}
		})
	}
}

func TestCRLFIsKept(t *testing.T) {
	t.Parallel()

	crlf := func(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") }
	for name, test := range cases {
		got := apply(t, test.edit, crlf(read(t, test.in+".in.go")))
		if want := crlf(read(t, test.want+".want.go")); got != want {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestWhatCantBeEditedSafely(t *testing.T) {
	t.Parallel()

	options := func(body string) string {
		return "package bootstrap\n\nimport laravel \"go.laravel.com\"\n\nfunc Options() laravel.Options {\n" + body + "\n}\n"
	}
	for name, test := range map[string]struct {
		src   string
		edit  edit
		lines string
	}{
		"packages from a function": {options("\treturn laravel.Options{Packages: packages()}"), packages, entry},
		"options in a variable":    {options("\to := laravel.Options{}\n\n\treturn o"), packages, entry},
		"two literals":             {options("\tif true {\n\t\treturn laravel.Options{}\n\t}\n\n\treturn laravel.Options{}"), packages, entry},
		"another import by that name": {
			"package panel\n\nimport \"example.com/panel\"\n",
			imports(source.Import{Path: "app/panel"}), `"app/panel"`,
		},
		"the import under another name": {
			"package panel\n\nimport w \"github.com/iz-ahmad/wheelhouse-go\"\n",
			imports(source.Import{Name: "wheelhouse", Path: "github.com/iz-ahmad/wheelhouse-go"}), `wheelhouse "github.com/iz-ahmad/wheelhouse-go"`,
		},
		"no list of resources": {
			"package panel\n", func(src []byte) ([]byte, error) { return source.AddResource("panel/panel.go", src, "Posts{}") }, "Posts{}",
		},
		"no such struct": {
			"package models\n", func(src []byte) ([]byte, error) {
				return source.AddField("models/user.go", src, "User", "IsAdmin bool")
			}, "IsAdmin bool",
		},
		"no All": {
			"package migrations\n", func(src []byte) ([]byte, error) { return source.AddToAll("migrations.go", src, "x") }, "x",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out, err := test.edit([]byte(test.src))
			var manual *source.ManualError
			if !errors.As(err, &manual) || out != nil {
				t.Fatalf("got %q, %v", out, err)
			}
			if !strings.Contains(manual.Lines, test.lines) || !strings.Contains(manual.Error(), manual.File) || manual.Why == "" {
				t.Errorf("got %+v", manual)
			}
		})
	}
}

func TestSessionUser(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]string{
		"m.Web.Append(auth.Session[models.User]{})":                         "models.User",
		"m.Web.Append(auth.Session[models.Member]{Username: \"name\"})":     "models.Member",
		"m.Web.Append(auth.RequestGuard[models.User]{})":                    "",
		"_ = auth.Session[models.User]{}; _ = auth.Session[models.Admin]{}": "",
		"_ = auth.Session[models.User]{}; _ = auth.Session[models.User]{}":  "models.User",
	} {
		pkg, name, ok := source.SessionUser([]byte("package bootstrap\n\nfunc f() { " + src + " }\n"))
		got := ""
		if ok {
			got = pkg + "." + name
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

func TestModels(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for name, content := range map[string]string{
		"b.go": "package models\n\ntype Post struct {\n\tmodel.Model\n\tID int64\n}\n\ntype draft struct{ ID int64 }\n\ntype Page[T any] struct{ ID T }\n\ntype Money struct{ Amount int64 }\n",
		"a.go": "package models\n\ntype Person struct{ ID, TeamID int64 }\n\nfunc (Person) TableName() string { return \"people\" }\n\n" +
			"type Entry struct{ ID int64 }\n\nfunc (e *Entry) TableName() string { return prefix + \"entries\" }\n",
		"a_test.go": "package models\n\ntype Fake struct{ ID int64 }\n",
		"notes.txt": "type Nope struct{ ID int64 }",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := source.Models(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Model{
		{Name: "Person", File: filepath.Join(dir, "a.go"), Table: "people"},
		{Name: "Entry", File: filepath.Join(dir, "a.go"), Computed: true},
		{Name: "Post", File: filepath.Join(dir, "b.go")},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "c.go"), []byte("package models\n\ntype"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Models(dir); err == nil || !strings.Contains(err.Error(), "c.go") {
		t.Errorf("got %v", err)
	}
}

func TestFindingATypeAndItsMethods(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for name, content := range map[string]string{
		"blog.go":    "package panel\n\ntype Posts struct{}\n\nfunc (Posts) Meta() {}\n",
		"posts_x.go": "package panel\n\nfunc (p *Posts) Table() {}\n\nfunc (Tags) Form() {}\n",
		"a_test.go":  "package panel\n\nfunc (Posts) Policy() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	file, ok, err := source.FindType(dir, "Posts")
	if err != nil || !ok || file != filepath.Join(dir, "blog.go") {
		t.Errorf("got %q, %t, %v", file, ok, err)
	}
	if _, ok, _ := source.FindType(dir, "Tags"); ok {
		t.Error("Tags isn't declared")
	}
	methods, err := source.Methods(dir, "Posts")
	if err != nil || !slices.Equal(slices.Sorted(maps.Keys(methods)), []string{"Meta", "Table"}) {
		t.Errorf("got %v, %v", methods, err)
	}
	if _, ok, err := source.FindType(filepath.Join(dir, "none"), "Posts"); ok || err != nil {
		t.Errorf("a missing directory: %t, %v", ok, err)
	}
}

func TestWhatIsChainedToOf(t *testing.T) {
	t.Parallel()

	src := []byte(read(t, "resource.in.go"))
	for model, want := range map[string][]string{"Post": {"Except", "Only"}, "User": {}, "Comment": nil} {
		calls, found, err := source.Chain("panel/panel.go", src, model)
		if err != nil || found != (want != nil) || !slices.Equal(calls, want) {
			t.Errorf("%s: got %v, %t, %v", model, calls, found, err)
		}
	}
}

func TestAppendingAndDroppingAnImport(t *testing.T) {
	t.Parallel()

	src := "package panel\n\nimport (\n\t\"app/models\"\n)\n\ntype Posts struct{ models.Post } // as it was\n"
	got, err := source.Append("panel/blog.go", []byte(src), "// Table lists.\nfunc (Posts) Table() {}\n")
	if want := src + "\n// Table lists.\nfunc (Posts) Table() {}\n"; err != nil || string(got) != want {
		t.Errorf("got %q, %v", got, err)
	}

	for src, want := range map[string]string{
		src: src,
		"package panel\n\nimport (\n\t\"app/models\"\n\t\"app/other\"\n)\n\nvar _ = other.X\n": "package panel\n\nimport (\n\t\"app/other\"\n)\n\nvar _ = other.X\n",
		"package panel\n\nimport \"app/models\"\n\nvar x = 1\n":                                "package panel\n\nvar x = 1\n",
	} {
		got, err := source.DropImport("panel/panel.go", []byte(src), "app/models")
		if err != nil || string(got) != want {
			t.Errorf("got %q, %v\nwant %q", got, err, want)
		}
	}
}

func TestReadingAnApplication(t *testing.T) {
	t.Parallel()

	fields, err := source.Fields([]byte("package models\n\ntype User struct {\n\tmodel.Model\n\tID      int64\n\tIsAdmin, Old bool\n\tRole    *Role\n}\n"), "User")
	if want := map[string]string{"ID": "int64", "IsAdmin": "bool", "Old": "bool", "Role": "*Role"}; err != nil || !maps.Equal(fields, want) {
		t.Errorf("got %v, %v", fields, err)
	}

	const module = "github.com/iz-ahmad/wheelhouse-go"
	for src, want := range map[string]bool{
		"package b\n\nimport \"" + module + "\"\n\nvar x = wheelhouse.New(c)\n":            true,
		"package b\n\nimport wheelhouse \"" + module + "\"\n\nvar x = wheelhouse.New(c)\n": true,
		"package b\n\nimport w \"" + module + "\"\n\nvar x = w.New[User](c)\n":             true,
		"package b\n\nimport \"other\"\n\nvar x = wheelhouse.New(c)\n":                     false,
	} {
		if got := source.Refers("b.go", []byte(src), module, "wheelhouse", "New"); got != want {
			t.Errorf("%q: %t", src, got)
		}
	}

	for gomod, want := range map[string]string{
		"module app\n\nrequire go.laravel.com v0.5.0\n":                            "app",
		"module \"my.dev/app\" // here\n\nrequire (\n\tgo.laravel.com v0.5.0\n)\n": "my.dev/app",
	} {
		if got := source.ModulePath([]byte(gomod)); got != want || !source.Requires([]byte(gomod), "go.laravel.com") {
			t.Errorf("%q: %q", gomod, got)
		}
	}
	if source.Requires([]byte("module app\n\n// go.laravel.com v0.5.0\nrequire go.laravel.community v1.0.0\n"), "go.laravel.com") {
		t.Error("another module was taken for the framework")
	}
}

func TestSwappingTheDriver(t *testing.T) {
	t.Parallel()

	const src = "package b\n\nimport (\n\t\"go.laravel.com/db\"\n\t\"go.laravel.com/db/postgres\"\n)\n\nvar d = []db.Driver{postgres.Driver}\n"
	got, ok, err := source.SwapDriver("b.go", []byte(src), "app", "go.laravel.com/db/postgres", "go.laravel.com/db/sqlite")
	want := "package b\n\nimport (\n\t\"go.laravel.com/db\"\n\t\"go.laravel.com/db/sqlite\"\n)\n\nvar d = []db.Driver{sqlite.Driver}\n"
	if err != nil || !ok || string(got) != want {
		t.Errorf("got %q, %t, %v", got, ok, err)
	}
	if _, ok, err := source.SwapDriver("b.go", got, "app", "go.laravel.com/db/postgres", "go.laravel.com/db/sqlite"); ok || err != nil {
		t.Errorf("again: %t, %v", ok, err)
	}
}
