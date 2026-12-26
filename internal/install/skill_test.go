package install_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

var (
	goBlocks = regexp.MustCompile("(?s)```go\n(.*?)```")
	guides   = regexp.MustCompile(`\b[a-z][a-z-]*\.md\b`)
	commands = regexp.MustCompile(`wheelhouse:[a-z-]+`)
	indent   = regexp.MustCompile(`(?m)^[ \t]+`)
)

func TestTheSkillMatchesThePackage(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	skill := string(data)
	if lines := strings.Count(skill, "\n"); lines > 120 {
		t.Errorf("%d lines", lines)
	}
	if !strings.HasPrefix(skill, "---\nname: wheelhouse\ndescription: ") {
		t.Error("it starts without a name and a description, as the framework's skills have")
	}

	compiled, err := os.ReadFile("../../skill_example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	blocks := goBlocks.FindAllStringSubmatch(skill, -1)
	if len(blocks) == 0 {
		t.Error("it shows no code")
	}
	for _, block := range blocks {
		if !strings.Contains(indent.ReplaceAllString(string(compiled), ""), indent.ReplaceAllString(block[1], "")) {
			t.Errorf("not in skill_example_test.go:\n%s", block[1])
		}
	}

	named := guides.FindAllString(skill, -1)
	if len(named) == 0 {
		t.Error("it names no guide")
	}
	for _, guide := range named {
		if guide == "AGENTS.md" {
			continue
		}
		//nolint:gosec // A name matched by guides has no path in it.
		if _, err := os.Stat("../../docs/" + guide); err != nil {
			t.Errorf("there is no docs/%s", guide)
		}
	}

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	list := client.Command("list")
	if len(commands.FindAllString(skill, -1)) == 0 {
		t.Error("it names no command")
	}
	for _, command := range commands.FindAllString(skill, -1) {
		list.AssertOutputContains(command)
	}
}

func TestTheGuidesCompile(t *testing.T) {
	t.Parallel()

	for guide, example := range map[string]string{
		"docs/installation.md": "installation_example_test.go",
		"docs/testing.md":      "wheelhousetest/example_test.go",
	} {
		//nolint:gosec // Both paths are written above.
		compiled, err := os.ReadFile("../../" + example)
		if err != nil {
			t.Fatal(err)
		}
		//nolint:gosec // As above.
		text, err := os.ReadFile("../../" + guide)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range goBlocks.FindAllStringSubmatch(string(text), -1) {
			if !strings.Contains(indent.ReplaceAllString(string(compiled), ""), indent.ReplaceAllString(block[1], "")) {
				t.Errorf("%s: not in %s:\n%s", guide, example, block[1])
			}
		}
	}
}
