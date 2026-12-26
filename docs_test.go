package wheelhouse_test

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	fenced  = regexp.MustCompile("(?ms)^```.*?^```$")
	link    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading = regexp.MustCompile(`(?m)^#{1,6} (.+)$`)
	dropped = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
)

// documents are the Markdown files of the repository that are published, by
// path. docs/plans stays on the maintainer's machine.
func documents(t *testing.T) map[string]string {
	t.Helper()

	out := map[string]string{}
	files := os.DirFS(".")
	names := []string{"README.md", "CHANGELOG.md", "CONTRIBUTING.md", "SECURITY.md", "AGENTS.md"}
	err := fs.WalkDir(files, "docs", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && name == "docs/plans":
			return fs.SkipDir
		case strings.HasSuffix(name, ".md"):
			names = append(names, name)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		text, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = fenced.ReplaceAllString(strings.ReplaceAll(string(text), "\r\n", "\n"), "")
	}

	return out
}

// links are a document's links within the repository, as a path and an anchor.
func links(from, text string) [][2]string {
	var out [][2]string
	for _, found := range link.FindAllStringSubmatch(text, -1) {
		if strings.Contains(found[1], ":") {
			continue
		}
		file, anchor, _ := strings.Cut(found[1], "#")
		if file == "" {
			file = from
		} else {
			file = path.Join(path.Dir(from), file)
		}
		out = append(out, [2]string{file, anchor})
	}

	return out
}

// anchors are the names GitHub gives a document's headings.
func anchors(text string) []string {
	var out []string
	for _, found := range heading.FindAllStringSubmatch(text, -1) {
		out = append(out, strings.ReplaceAll(dropped.ReplaceAllString(strings.ToLower(found[1]), ""), " ", "-"))
	}

	return out
}

func TestEveryLinkLeadsSomewhere(t *testing.T) {
	t.Parallel()

	all := documents(t)
	for name, text := range all {
		for _, to := range links(name, text) {
			file, anchor := to[0], to[1]
			if _, err := os.Stat(file); err != nil {
				t.Errorf("%s: %s doesn't exist", name, file)

				continue
			}
			if anchor != "" && !slices.Contains(anchors(all[file]), anchor) {
				t.Errorf("%s: %s has no heading #%s", name, file, anchor)
			}
		}
	}
}

func TestEveryGuideIsListed(t *testing.T) {
	t.Parallel()

	all := documents(t)
	var listed []string
	for _, to := range links("docs/README.md", all["docs/README.md"]) {
		listed = append(listed, to[0])
	}
	for name := range all {
		if strings.HasPrefix(name, "docs/") && name != "docs/README.md" && !slices.Contains(listed, name) {
			t.Errorf("docs/README.md doesn't list %s", name)
		}
	}
}
