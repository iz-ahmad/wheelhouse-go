package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/console"
)

// app is a new application, as the installer's library tests have it.
func app(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../internal/install/testdata/app")); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

type result struct {
	code   int
	output string
	ran    []string
}

// installed runs the installer, answering its questions with input, and
// failing the go command that starts with failing.
func installed(t *testing.T, dir, input, failing, says string, args ...string) result {
	t.Helper()

	var r result
	var out strings.Builder
	var stdin io.Reader
	if !slices.Contains(args, "-n") {
		stdin = strings.NewReader(input)
	}
	r.code = run(t.Context(), args, dir, console.New(stdin, &out, &out), func(_ context.Context, in, name string, args ...string) ([]byte, error) {
		if in != dir {
			t.Errorf("ran in %s", in)
		}
		line := name + " " + strings.Join(args, " ")
		r.ran = append(r.ran, line)
		if failing != "" && strings.HasPrefix(line, failing) {
			return []byte(says), errors.New("exit status 1")
		}

		return nil, nil
	})
	r.output = out.String()

	return r
}

func stamps(t *testing.T, dir string) map[string]time.Time {
	t.Helper()

	out := map[string]time.Time{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		out[path] = info.ModTime()

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func says(t *testing.T, r result, code int, wants ...string) {
	t.Helper()

	if r.code != code {
		t.Errorf("exit %d, want %d:\n%s", r.code, code, r.output)
	}
	for _, want := range wants {
		if !strings.Contains(r.output, want) {
			t.Errorf("no %q in:\n%s", want, r.output)
		}
	}
}

func TestInstallingFromTheCommandLine(t *testing.T) {
	t.Parallel()

	dir := app(t, nil)
	r := installed(t, dir, "", "", "", "-n")

	says(t, r, 0, "panel/panel.go", "laravel migrate", "laravel wheelhouse:make-user", "laravel serve", "http://localhost:8000/admin")
	want := []string{"go get github.com/iz-ahmad/wheelhouse-go@latest", "go mod tidy", "go run . list"}
	if !slices.Equal(r.ran, want) {
		t.Errorf("ran %v", r.ran)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel/panel.go")); err != nil {
		t.Error(err)
	}
}

func TestAModuleAlreadyRequiredIsNotFetched(t *testing.T) {
	t.Parallel()

	dir := app(t, map[string]string{"go.mod": "module app\n\nrequire (\n\tgo.laravel.com v0.5.0\n\tgithub.com/iz-ahmad/wheelhouse-go v0.1.0\n)\n"})
	r := installed(t, dir, "", "", "", "-n")

	if !slices.Equal(r.ran, []string{"go mod tidy", "go run . list"}) {
		t.Errorf("ran %v", r.ran)
	}
}

func TestChoosingModels(t *testing.T) {
	t.Parallel()

	dir := app(t, nil)
	says(t, installed(t, dir, "Post\nyes\n", "", ""), 0, "Which models should the panel show?")

	data, err := fs.ReadFile(os.DirFS(dir), "panel/panel.go")
	if err != nil || !strings.Contains(string(data), "models.Post]()") || strings.Contains(string(data), "models.User]()") {
		t.Errorf("got %v:\n%s", err, data)
	}
}

func TestSayingNoWritesNothing(t *testing.T) {
	t.Parallel()

	dir := app(t, nil)
	before := stamps(t, dir)
	r := installed(t, dir, "\nno\n", "", "")

	says(t, r, 0, "Make these changes?", "Nothing was written.")
	if len(r.ran) != 0 || !maps.Equal(before, stamps(t, dir)) {
		t.Errorf("ran %v, or files changed", r.ran)
	}
}

func TestADryRunWritesNothing(t *testing.T) {
	t.Parallel()

	dir := app(t, nil)
	before := stamps(t, dir)
	r := installed(t, dir, "", "", "", "--dry-run", "-n", "--sqlite")

	says(t, r, 0, "panel/panel.go", "bootstrap/app.go", "Nothing was written.")
	if len(r.ran) != 0 || !maps.Equal(before, stamps(t, dir)) {
		t.Errorf("ran %v, or files changed", r.ran)
	}
}

func TestTheInstallerNeverPrintsEnvValues(t *testing.T) {
	t.Parallel()

	//nolint:gosec // Invented secrets, to see that none is printed.
	env := map[string]string{".env": "DATABASE_URL=postgres://u:hunter2@h/x\nAPP_KEY=base64:abc\nAPP_URL=http://admin:letmein@shop.test\n"}
	leaked := "panic: cannot dial postgres://u:hunter2@h/x (password hunter2) with key base64:abc"

	for name, r := range map[string]result{
		"a run":     installed(t, app(t, env), "", "", "", "-n", "--sqlite"),
		"a dry run": installed(t, app(t, env), "", "", "", "-n", "--sqlite", "--dry-run"),
		"an error":  installed(t, app(t, env), "", "go run", leaked, "-n"),
	} {
		for _, secret := range []string{"hunter2", "base64:abc", "letmein"} {
			if strings.Contains(r.output, secret) {
				t.Errorf("%s printed %q:\n%s", name, secret, r.output)
			}
		}
		says(t, r, r.code, "panel/panel.go")
	}
}

func TestAFailedStartIsExplained(t *testing.T) {
	t.Parallel()

	r := installed(t, app(t, nil), "", "go run", "Config.Resources[0]: something is wrong", "-n")

	says(t, r, 1, "Config.Resources[0]: something is wrong", "The files are written")
}

func TestAFailedFetchWritesNothing(t *testing.T) {
	t.Parallel()

	dir := app(t, nil)
	before := stamps(t, dir)

	says(t, installed(t, dir, "", "go get", "no network", "-n"), 1, "no network", "Nothing was written.")
	if !maps.Equal(before, stamps(t, dir)) {
		t.Error("files changed")
	}
}

func TestOutsideAnApplication(t *testing.T) {
	t.Parallel()

	says(t, installed(t, t.TempDir(), "", "", "", "-n"), 1, "Run this in a Laravel Go application's root, where go.mod is.")
}

func TestWrongUsage(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--nope"}, {"extra"}} {
		says(t, installed(t, app(t, nil), "", "", "", args...), 2, "--models", "--sqlite", "--dry-run")
	}
}

func TestTheInstallersOwnVersion(t *testing.T) {
	t.Parallel()

	for version, want := range map[string]string{
		"v0.1.0": "v0.1.0", "v0.1.1-0.20261226091500-0123456789ab": "v0.1.1-0.20261226091500-0123456789ab",
		"(devel)": "latest", "": "latest", "v0.1.0+dirty": "latest",
	} {
		if got := fetched(version); got != want {
			t.Errorf("%q: %q", version, got)
		}
	}
}
