package install_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iz-ahmad/wheelhouse-go/internal/install"
	"github.com/iz-ahmad/wheelhouse-go/internal/source"
)

var at = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

const (
	migration = "database/migrations/2026_01_02_030405_add_is_admin_to_users_table.go"
	skill     = ".agents/skills/wheelhouse/SKILL.md"
)

// app is a copy of testdata/app, changed by files, where "" removes one.
func app(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/app")); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if content == "" {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}

			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func tree(t *testing.T, dir string) map[string]string {
	t.Helper()

	out := map[string]string{}
	files := os.DirFS(dir)
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, path)
		out[path] = string(data)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func file(t *testing.T, path string) string {
	t.Helper()

	data, err := fs.ReadFile(os.DirFS("testdata"), path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func plan(t *testing.T, dir string, o install.Options) (install.Plan, error) {
	t.Helper()

	o.Now = at
	found, err := install.Look(dir)
	if err != nil {
		return install.Plan{}, err
	}

	return install.Prepare(dir, found, o)
}

// apply installs, and returns the files that are new or different.
func apply(t *testing.T, dir string, o install.Options) (map[string]string, install.Plan) {
	t.Helper()

	before := tree(t, dir)
	p, err := plan(t, dir, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Write(dir); err != nil {
		t.Fatal(err)
	}
	changed := tree(t, dir)
	for path, content := range before {
		if _, there := changed[path]; !there {
			t.Errorf("%s was removed", path)
		}
		if changed[path] == content {
			delete(changed, path)
		}
	}
	var listed []string
	for _, c := range p.Changes {
		listed = append(listed, c.Path)
		if c.What == "" || strings.Contains(c.What, "\n") {
			t.Errorf("%s: What is %q", c.Path, c.What)
		}
		if _, existed := before[c.Path]; c.New == existed {
			t.Errorf("%s: New is %t", c.Path, c.New)
		}
	}
	slices.Sort(listed)
	if got := slices.Sorted(maps.Keys(changed)); !slices.Equal(listed, got) {
		t.Errorf("the plan lists %v and %v changed", listed, got)
	}

	return changed, p
}

func same(t *testing.T, changed map[string]string, want map[string]string) {
	t.Helper()

	for path, content := range want {
		if changed[path] != content {
			t.Errorf("%s:\n%s\nwant:\n%s", path, changed[path], content)
		}
	}
	if got, names := slices.Sorted(maps.Keys(changed)), slices.Sorted(maps.Keys(want)); !slices.Equal(got, names) {
		t.Errorf("changed %v, want %v", got, names)
	}
}

func wanted(t *testing.T) map[string]string {
	t.Helper()

	shipped, err := os.ReadFile("skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{skill: string(shipped)}
	for _, path := range []string{"bootstrap/app.go", "models/user.go", migration, "database/migrations/migrations.go", "panel/panel.go", "AGENTS.md"} {
		want[path] = file(t, "want/"+path)
	}

	return want
}

func TestInstalling(t *testing.T) {
	t.Parallel()

	changed, _ := apply(t, app(t, nil), install.Options{})

	same(t, changed, wanted(t))
}

func TestInstallingTwiceChangesNothing(t *testing.T) {
	t.Parallel()

	for _, o := range []install.Options{{}, {SQLite: true}} {
		dir := app(t, nil)
		apply(t, dir, o)

		changed, p := apply(t, dir, o)
		if len(changed) != 0 || len(p.Changes) != 0 || !slices.Equal(p.Notes, []string{"Wheelhouse is already installed."}) {
			t.Errorf("%+v: %v, %v", o, changed, p.Notes)
		}
	}
}

func TestChosenModels(t *testing.T) {
	t.Parallel()

	changed, _ := apply(t, app(t, nil), install.Options{Models: []string{"post"}})

	if got := changed["panel/panel.go"]; !strings.Contains(got, "resource.Of[models.Post](),\n\t}") || strings.Contains(got, "resource.Of[models.User]") {
		t.Errorf("got:\n%s", got)
	}

	_, err := plan(t, app(t, nil), install.Options{Models: []string{"Pots"}})
	if err == nil || err.Error() != "There is no model named Pots in models/. Did you mean Post?" {
		t.Errorf("got %v", err)
	}
}

func TestAnUnusualBootstrapWritesNothing(t *testing.T) {
	t.Parallel()

	unusual := strings.Replace(file(t, "app/bootstrap/app.go"), "return laravel.Options{", "options := laravel.Options{", 1)
	unusual = strings.TrimSuffix(unusual, "}\n") + "\n\treturn options\n}\n"
	dir := app(t, map[string]string{"bootstrap/app.go": unusual})
	before := tree(t, dir)

	_, err := plan(t, dir, install.Options{})
	var manual *source.ManualError
	if !errors.As(err, &manual) || manual.File != "bootstrap/app.go" {
		t.Fatalf("got %v", err)
	}
	for _, want := range []string{
		"Packages: []laravel.Package{wheelhouse.New(panel.Configure)},",
		`wheelhouse "github.com/iz-ahmad/wheelhouse-go"`, `"app/panel"`,
	} {
		if !strings.Contains(manual.Lines, want) {
			t.Errorf("no %s in %q", want, manual.Lines)
		}
	}
	if !maps.Equal(before, tree(t, dir)) {
		t.Error("files changed")
	}

	added := strings.Replace(unusual, "\n\treturn options", "\n\toptions.Packages = []laravel.Package{wheelhouse.New(panel.Configure)}\n\treturn options", 1)
	added = strings.Replace(added, `"app/models"`, "wheelhouse \"github.com/iz-ahmad/wheelhouse-go\"\n\t\"app/models\"\n\t\"app/panel\"", 1)
	if err := os.WriteFile(filepath.Join(dir, "bootstrap/app.go"), []byte(added), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, _ := apply(t, dir, install.Options{})
	want := wanted(t)
	delete(want, "bootstrap/app.go")
	same(t, changed, want)
}

func TestAnApplicationWithoutSessionUsers(t *testing.T) {
	t.Parallel()

	without := strings.Replace(file(t, "app/bootstrap/app.go"), "m.Web.Append(auth.Session[models.User]{})", "", 1)
	_, err := install.Look(app(t, map[string]string{"bootstrap/app.go": without}))

	want := "bootstrap/app.go has no auth.Session[…] middleware, so nobody can sign in. Set up authentication first: https://go.laravel.com/docs/authentication"
	if err == nil || err.Error() != want {
		t.Errorf("got %v", err)
	}
}

func TestAUserModelWithAFlagOfItsOwn(t *testing.T) {
	t.Parallel()

	user := strings.Replace(file(t, "app/models/user.go"), "Password string `json:\"-\"`", "Password string `json:\"-\"`\n\tAdmin    bool", 1)
	changed, _ := apply(t, app(t, map[string]string{"models/user.go": user}), install.Options{})

	want := wanted(t)
	delete(want, "models/user.go")
	delete(want, migration)
	delete(want, "database/migrations/migrations.go")
	want["panel/panel.go"] = strings.ReplaceAll(want["panel/panel.go"], "IsAdmin", "Admin")
	same(t, changed, want)
}

func TestAUserModelWithAnotherIsAdmin(t *testing.T) {
	t.Parallel()

	for name, user := range map[string]string{
		"a method": file(t, "app/models/user.go") + "\nfunc (u User) IsAdmin() bool { return u.ID == 1 }\n",
		"a number": strings.Replace(file(t, "app/models/user.go"), "Password string `json:\"-\"`", "IsAdmin  int", 1),
	} {
		_, err := plan(t, app(t, map[string]string{"models/user.go": user}), install.Options{})
		if err == nil || !strings.Contains(err.Error(), "models.User already has IsAdmin") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestACustomUsersTable(t *testing.T) {
	t.Parallel()

	named := file(t, "app/models/user.go") + "\nfunc (User) TableName() string { return \"people\" }\n"
	changed, _ := apply(t, app(t, map[string]string{"models/user.go": named}), install.Options{})

	got := changed["database/migrations/2026_01_02_030405_add_is_admin_to_people_table.go"]
	if !strings.Contains(got, `schema.Alter(ctx, "people",`) || !strings.Contains(got, "func addIsAdminToPeopleTable(") {
		t.Errorf("got:\n%s\n%v", got, slices.Sorted(maps.Keys(changed)))
	}

	computed := file(t, "app/models/user.go") + "\nfunc (u User) TableName() string { return prefix + \"people\" }\n"
	_, err := plan(t, app(t, map[string]string{"models/user.go": computed}), install.Options{})
	var manual *source.ManualError
	if !errors.As(err, &manual) || !strings.Contains(manual.Lines, `t.Boolean("is_admin").Default(false)`) {
		t.Errorf("got %v", err)
	}
}

func TestFilesThatExistAreKept(t *testing.T) {
	t.Parallel()

	changed, p := apply(t, app(t, map[string]string{"panel/panel.go": "package panel\n", skill: "mine\n"}), install.Options{})

	same(t, changed, map[string]string{
		"bootstrap/app.go": file(t, "want/bootstrap/app.go"),
		"AGENTS.md":        file(t, "want/AGENTS.md"),
	})
	for _, want := range []string{"panel/panel.go exists, so it's kept.", skill + " exists, so it's kept."} {
		if !slices.Contains(p.Notes, want) {
			t.Errorf("no note %q in %v", want, p.Notes)
		}
	}
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	//nolint:gosec // Invented, to see the old line kept.
	const env = "APP_KEY=base64:abc\r\nDATABASE_URL=postgres://u:hunter2@h/x\r\n"
	const url = "DATABASE_URL=sqlite:storage/database.sqlite"
	changed, _ := apply(t, app(t, map[string]string{".env": env}), install.Options{SQLite: true})

	bootstrap := changed["bootstrap/app.go"]
	if !strings.Contains(bootstrap, "[]db.Driver{sqlite.Driver}") || !strings.Contains(bootstrap, `"go.laravel.com/db/sqlite"`) || strings.Contains(bootstrap, "postgres") {
		t.Errorf("got:\n%s", bootstrap)
	}
	for path, want := range map[string]string{
		".env":         "APP_KEY=base64:abc\r\n# DATABASE_URL=postgres://u:hunter2@h/x\r\n" + url + "\r\n",
		".env.example": "APP_URL=http://localhost:8000\n# DATABASE_URL=postgres://postgres@127.0.0.1/laravel\n" + url + "\nSESSION_DRIVER=database\n",
		".gitignore":   "*.log\n.env\n/storage/*.sqlite*\n",
	} {
		if changed[path] != want {
			t.Errorf("%s: got %q, want %q", path, changed[path], want)
		}
	}

	dir := app(t, nil)
	apply(t, dir, install.Options{SQLite: true})
	if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
		t.Error("an .env was made")
	}

	mysql := strings.ReplaceAll(file(t, "app/bootstrap/app.go"), "postgres", "mysql")
	changed, p := apply(t, app(t, map[string]string{"bootstrap/app.go": mysql, ".env": env}), install.Options{SQLite: true})
	for _, path := range []string{".env", ".env.example", ".gitignore"} {
		if _, touched := changed[path]; touched {
			t.Errorf("%s changed", path)
		}
	}
	if !slices.Contains(p.Notes, "The application doesn't use PostgreSQL, so its database is left as it is.") {
		t.Errorf("got %v", p.Notes)
	}
}

func TestOutsideAnApplication(t *testing.T) {
	t.Parallel()

	for _, mod := range []string{"", "module app\n\nrequire example.com/other v1.0.0\n"} {
		_, err := install.Look(app(t, map[string]string{"go.mod": mod}))
		if err == nil || err.Error() != "Run this in a Laravel Go application's root, where go.mod is." {
			t.Errorf("%q: %v", mod, err)
		}
	}
}

func TestALinkOutOfTheApplicationIsRefused(t *testing.T) {
	t.Parallel()

	for _, link := range []string{"panel", ".agents"} {
		dir, elsewhere := app(t, nil), t.TempDir()
		if err := os.Symlink(elsewhere, filepath.Join(dir, link)); err != nil {
			t.Skip("no symbolic links here:", err)
		}

		p, err := plan(t, dir, install.Options{})
		if err == nil {
			err = p.Write(dir)
		}
		if err == nil {
			t.Errorf("%s: no error", link)
		}
		if got := tree(t, elsewhere); len(got) != 0 {
			t.Errorf("%s: written outside: %v", link, got)
		}
	}
}
