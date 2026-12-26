package install_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/install"
	"github.com/iz-ahmad/wheelhouse-go/internal/source"
)

const list = "database/migrations/migrations.go"

func flagged(t *testing.T) string {
	t.Helper()

	return strings.Replace(file(t, "app/models/user.go"), "Password string `json:\"-\"`", "Password string `json:\"-\"`\n\tIsAdmin  bool   `json:\"-\" db:\",default\"`", 1)
}

func TestAFailedWriteChangesNothing(t *testing.T) {
	t.Parallel()

	dir := app(t, nil)
	before := tree(t, dir)
	p, err := plan(t, dir, install.Options{SQLite: true})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, list)
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}

	err = p.Write(dir)

	if err == nil || !strings.Contains(err.Error(), list) || !strings.Contains(err.Error(), "are as they were") {
		t.Errorf("got %v", err)
	}
	if after := tree(t, dir); !maps.Equal(before, after) {
		t.Errorf("files changed: %v, then %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// A run that was stopped midway leaves the flag and its migration behind.
func TestARerunListsAMigrationThatIsNot(t *testing.T) {
	t.Parallel()

	written := file(t, "want/database/migrations/2026_01_02_030405_add_is_admin_to_users_table.go")
	dir := app(t, map[string]string{"models/user.go": flagged(t), migration: written})

	changed, _ := apply(t, dir, install.Options{})

	if got, want := changed[list], file(t, "want/"+list); got != want {
		t.Errorf("got:\n%s", got)
	}
	if _, again := changed[migration]; again {
		t.Error("the migration was written again")
	}
}

// The field was taken out of the model and the migration kept.
func TestAMigrationThatExistsIsNotWrittenTwice(t *testing.T) {
	t.Parallel()

	const older = "database/migrations/2025_05_05_000000_add_is_admin_to_users_table.go"
	written := file(t, "want/database/migrations/2026_01_02_030405_add_is_admin_to_users_table.go")
	changed, _ := apply(t, app(t, map[string]string{older: written}), install.Options{})

	if _, second := changed[migration]; second {
		t.Error("a second migration was written")
	}
	want := `{Name: "2025_05_05_000000_add_is_admin_to_users_table", Run: addIsAdminToUsersTable},`
	if !strings.Contains(changed[list], want) || !strings.Contains(changed["models/user.go"], "IsAdmin") {
		t.Errorf("got:\n%s\n%s", changed[list], changed["models/user.go"])
	}
}

func TestAListThatCantBeEditedShowsEveryLine(t *testing.T) {
	t.Parallel()

	built := "package migrations\n\nimport \"go.laravel.com/db\"\n\nvar All = build()\n\nfunc build() []db.Migration { return nil }\n"
	for name, content := range map[string]string{"a list built by a function": built, "no list": ""} {
		dir := app(t, map[string]string{list: content})
		before := tree(t, dir)

		_, err := plan(t, dir, install.Options{})

		var manual *source.ManualError
		if !errors.As(err, &manual) || manual.File != list {
			t.Fatalf("%s: got %v", name, err)
		}
		for _, want := range []string{
			"models/user.go", "IsAdmin bool `json:\"-\" db:\",default\"`",
			"database/migrations/2026_01_02_030405_add_is_admin_to_users_table.go",
			"func addIsAdminToUsersTable(ctx context.Context) error {", `t.Boolean("is_admin").Default(false)`,
			`{Name: "2026_01_02_030405_add_is_admin_to_users_table", Run: addIsAdminToUsersTable},`,
		} {
			if !strings.Contains(manual.Lines, want) {
				t.Errorf("%s: no %q in %q", name, want, manual.Lines)
			}
		}
		if !maps.Equal(before, tree(t, dir)) {
			t.Errorf("%s: files changed", name)
		}
	}

	// Once the lines are added, however the list is built, the install goes on.
	written := file(t, "want/database/migrations/2026_01_02_030405_add_is_admin_to_users_table.go")
	added := strings.Replace(built, "return nil", `return []db.Migration{{Name: "2026_01_02_030405_add_is_admin_to_users_table", Run: addIsAdminToUsersTable}}`, 1)
	changed, _ := apply(t, app(t, map[string]string{list: added, migration: written, "models/user.go": flagged(t)}), install.Options{})
	if _, made := changed["panel/panel.go"]; !made {
		t.Errorf("no panel in %v", slices.Sorted(maps.Keys(changed)))
	}
}

func TestSQLiteLeavesACommentedURLAlone(t *testing.T) {
	t.Parallel()

	env := "# DATABASE_URL=sqlite:old\nDATABASE_URL=\nAPP_URL=http://localhost:8000\n"
	changed, _ := apply(t, app(t, map[string]string{".env.example": env}), install.Options{SQLite: true})

	want := "# DATABASE_URL=sqlite:old\n# DATABASE_URL=\nDATABASE_URL=sqlite:storage/database.sqlite\nAPP_URL=http://localhost:8000\n"
	if got := changed[".env.example"]; got != want {
		t.Errorf("got %q", got)
	}
}

func TestAPanelDirectoryThatIsTakenWritesNothing(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ file, content, says string }{
		"its own Configure":   {"panel/device.go", "package panel\n\nfunc Configure() {}\n", "panel/device.go already declares Configure"},
		"another package":     {"panel/device.go", "package device\n", "panel/device.go is package device"},
		"a variable so named": {"panel/device.go", "package panel\n\nvar Configure = 1\n", "panel/device.go already declares Configure"},
	} {
		dir := app(t, map[string]string{test.file: test.content})
		before := tree(t, dir)

		_, err := plan(t, dir, install.Options{})

		if err == nil || !strings.Contains(err.Error(), test.says) {
			t.Errorf("%s: got %v", name, err)
		}
		if !maps.Equal(before, tree(t, dir)) {
			t.Errorf("%s: files changed", name)
		}
	}
}

func TestAPanelRegisteredByHandGetsNoUnusedPanel(t *testing.T) {
	t.Parallel()

	own := strings.Replace(file(t, "app/bootstrap/app.go"), "Migrations: migrations.All,", "Migrations: migrations.All,\n\t\tPackages:   []laravel.Package{wheelhouse.New[models.User]()},", 1)
	own = strings.Replace(own, `"app/database/migrations"`, "wheelhouse \"github.com/iz-ahmad/wheelhouse-go\"\n\n\t\"app/database/migrations\"", 1)

	changed, p := apply(t, app(t, map[string]string{"bootstrap/app.go": own}), install.Options{})

	for _, path := range []string{"panel/panel.go", "models/user.go", migration, list, "bootstrap/app.go"} {
		if _, there := changed[path]; there {
			t.Errorf("%s changed", path)
		}
	}
	want := "bootstrap/ adds the panel without panel.Configure, so panel/panel.go and the IsAdmin flag it asks for aren't added."
	if !slices.Contains(p.Notes, want) {
		t.Errorf("notes: %v", p.Notes)
	}
}

func TestReusingAFlagIsSaid(t *testing.T) {
	t.Parallel()

	user := strings.Replace(file(t, "app/models/user.go"), "Password string `json:\"-\"`", "Password string `json:\"-\"`\n\tAdmin    bool", 1)
	_, p := apply(t, app(t, map[string]string{"models/user.go": user}), install.Options{})

	want := "models.User already has Admin, so everyone it is true for may do everything in the panel."
	if !slices.Contains(p.Notes, want) {
		t.Errorf("notes: %v", p.Notes)
	}
}
