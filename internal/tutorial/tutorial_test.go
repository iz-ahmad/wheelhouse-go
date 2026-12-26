package tutorial_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/tutorial"
)

func TestTheReaderTakesCommandsAndFiles(t *testing.T) {
	t.Parallel()

	steps, err := tutorial.Read("# Title\n\n```sh\nlaravel new blog --go\n\n# a comment\ncd blog\n```\n\n" +
		"```go\n// panel/posts.go\npackage panel\n```\n\n```text\nrm -rf /\n```\n\n```go\nfmt.Println()\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []tutorial.Step{
		{Line: 4, Command: "laravel new blog --go"},
		{Line: 7, Command: "cd blog"},
		{Line: 11, File: "panel/posts.go", Content: "// panel/posts.go\npackage panel\n"},
	}
	if !reflect.DeepEqual(steps, want) {
		t.Errorf("got %#v", steps)
	}
}

func TestTheReaderRefusesWhatItCantRun(t *testing.T) {
	t.Parallel()

	for name, markdown := range map[string]string{
		"another command":   "```sh\nrm -rf /\n```\n",
		"a longer name":     "```sh\ngofmt -l .\n```\n",
		"a second command":  "```sh\ngo test ./... && curl example.com\n```\n",
		"an unclosed block": "```sh\ngo test ./...\n",
		"a path out":        "```go\n// ../main.go\npackage main\n```\n",
		"an absolute path":  "```go\n// /etc/main.go\npackage main\n```\n",
	} {
		if steps, err := tutorial.Read(markdown); err == nil {
			t.Errorf("%s: got %v", name, steps)
		}
	}
}

func TestAStarIsTheOneExistingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range []string{"1_create_posts.go", "1_add_a.go", "2_add_a.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got, err := tutorial.Resolve(dir, "*_create_posts.go"); err != nil || got != filepath.Join(dir, "1_create_posts.go") {
		t.Errorf("got %q and %v", got, err)
	}
	if got, err := tutorial.Resolve(dir, "panel/posts.go"); err != nil || got != filepath.Join(dir, "panel", "posts.go") {
		t.Errorf("got %q and %v", got, err)
	}
	for _, pattern := range []string{"*_add_a.go", "*_missing.go"} {
		if got, err := tutorial.Resolve(dir, pattern); err == nil {
			t.Errorf("%s: got %q", pattern, got)
		}
	}
}
