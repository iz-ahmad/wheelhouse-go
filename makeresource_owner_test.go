package wheelhouse_test

import (
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// Blog manages posts under another name.
type Blog struct{ resource.Base[testapp.Post] }

const blogFile = `package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

type Blog struct{ resource.Base[models.Post] }
`

func unchanged(t *testing.T, a app, before map[string]string, except ...string) {
	t.Helper()

	after := a.read()
	for _, name := range except {
		delete(after, name)
		delete(before, name)
	}
	if len(after) != len(before) {
		t.Errorf("files appeared: %v", after)
	}
	for name, content := range after {
		if content != before[name] {
			t.Errorf("%s changed:\n%s", name, content)
		}
	}
}

// The list is read where it is written inline, and the running panel says what
// manages the model however the list was built.
func TestAResourceListedElsewhereIsntListedTwice(t *testing.T) {
	t.Parallel()

	const inline = "\tcfg.Resources = []resource.Resource{\n\t\tresource.Of[models.Post](),\n\t}\n"
	for name, list := range map[string]string{
		"held in a variable": "\tposts := resource.Of[models.Post]().Except(\"body\")\n\tcfg.Resources = []resource.Resource{\n\t\tposts,\n\t}\n",
		"appended":           "\tcfg.Resources = []resource.Resource{}\n\tcfg.Resources = append(cfg.Resources, resource.Of[models.Post]().Except(\"body\"))\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := newApp(t, map[string]string{"panel/panel.go": strings.Replace(listOfPosts, inline, list, 1)})
			before := a.read()
			client := a.client(managing(resource.Of[testapp.Post]().Except("body")))

			client.Command("wheelhouse:make-resource Post").AssertSuccessful().
				AssertErrorOutputContains("Put Posts{} in place of resource.Of[models.Post]() in Config.Resources yourself.")

			written := a.read()["panel/posts.go"]
			if !strings.Contains(written, "func (Posts) Table()") || !strings.Contains(written, "func (Posts) Form()") || strings.Contains(written, "body") {
				t.Errorf("got:\n%s", written)
			}
			unchanged(t, a, before, "panel/posts.go")
		})
	}
}

func TestAModelAnotherTypeManages(t *testing.T) {
	t.Parallel()

	a := newApp(t, map[string]string{
		"panel/blog.go":  blogFile,
		"panel/panel.go": strings.Replace(listOfPosts, "resource.Of[models.Post]()", "Blog{}", 1),
	})
	before := a.read()
	client := a.client(managing(Blog{}))

	client.Command("wheelhouse:make-resource Post").AssertSuccessful().
		AssertErrorOutputContains("Blog already manages Post, so it was used.").
		AssertErrorOutputContains("Nothing to change.")
	unchanged(t, a, before)

	before = a.read()
	client.Command("wheelhouse:make-resource Post --table").AssertSuccessful().AssertErrorOutputContains("Updated panel/blog.go")
	if got := a.read()["panel/blog.go"]; !strings.Contains(got, "func (Blog) Table() []column.Column {") {
		t.Errorf("got:\n%s", got)
	}
	unchanged(t, a, before, "panel/blog.go")
}

func TestAModelManagedOutsideThePanelDirectory(t *testing.T) {
	t.Parallel()

	a := newApp(t, nil)
	before := a.read()

	a.client(managing(Blog{})).Command("wheelhouse:make-resource Post --table").AssertFailed().
		AssertErrorOutputContains("Blog already manages Post, and panel/ doesn't declare it. Change it where it is.")
	unchanged(t, a, before)
}

func TestMakeResourceLeavesANameThatIsTaken(t *testing.T) {
	t.Parallel()

	for name, taken := range map[string]string{
		"a variable":      "var Posts = 1",
		"a function":      "func Posts() {}",
		"another type":    "type Posts []string",
		"another model's": "type Posts struct{ resource.Base[models.User] }",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := newApp(t, map[string]string{
				"models/more.go": "package models\n\ntype User struct{ ID int64 }\n",
				"panel/taken.go": "package panel\n\n" + taken + "\n",
			})
			before := a.read()

			a.client(postsPanel()).Command("wheelhouse:make-resource Post --table").AssertFailed().
				AssertErrorOutputContains("panel/taken.go already uses the name Posts for something else.")
			unchanged(t, a, before)
		})
	}
}
