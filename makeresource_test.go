package wheelhouse_test

import (
	"go/build"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

const listOfPosts = `package panel

import (
	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

func Configure(cfg *wheelhouse.Config[models.User]) {
	cfg.CanAccess = auth.Ability[models.User](nil)
	cfg.Resources = []resource.Resource{
		resource.Of[models.Post](),
	}
}
`

const plainPosts = `package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

// Posts is the panel's resource for models.Post.
type Posts struct{ resource.Base[models.Post] }
`

// app is an application's source on disk, beside the running test panel.
type app struct {
	t   *testing.T
	dir string
}

func newApp(t *testing.T, files map[string]string) app {
	t.Helper()

	a := app{t: t, dir: t.TempDir()}
	all := map[string]string{
		"go.mod":         "module app\n\ngo 1.27\n",
		"models/post.go": "package models\n\ntype Post struct{ ID int64 }\n",
		"panel/panel.go": listOfPosts,
	}
	for name, content := range files {
		all[name] = content
	}
	for name, content := range all {
		if content == "" {
			continue
		}
		path := filepath.Join(a.dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return a
}

func (a app) client(configure func(*settings)) *laraveltest.Client {
	return serve(a.t, configure, laraveltest.Env(map[string]string{"APP_BASE_PATH": a.dir}))
}

// read is every file of the application, by its path.
func (a app) read() map[string]string {
	a.t.Helper()

	out := map[string]string{}
	files := os.DirFS(a.dir)
	for _, pattern := range []string{"go.mod", "*/*.go"} {
		names, err := filepath.Glob(filepath.Join(a.dir, pattern))
		if err != nil {
			a.t.Fatal(err)
		}
		for _, name := range names {
			relative, err := filepath.Rel(a.dir, name)
			if err != nil {
				a.t.Fatal(err)
			}
			data, err := fs.ReadFile(files, filepath.ToSlash(relative))
			if err != nil {
				a.t.Fatal(err)
			}
			out[filepath.ToSlash(relative)] = string(data)
			if strings.HasSuffix(name, ".go") {
				if formatted, err := format.Source(data); err != nil || string(formatted) != string(data) {
					a.t.Errorf("%s isn't formatted: %v\n%s", relative, err, data)
				}
			}
		}
	}

	return out
}

func postsPanel() func(*settings) { return managing(resource.Of[testapp.Post]()) }

func TestMakingAResource(t *testing.T) {
	t.Parallel()

	a := newApp(t, nil)
	client := a.client(postsPanel())

	client.Command("wheelhouse:make-resource models.Post").AssertSuccessful().
		AssertErrorOutputContains("Created panel/posts.go").
		AssertErrorOutputContains("Posts{} replaces resource.Of[models.Post]() in panel/panel.go")

	files := a.read()
	if files["panel/posts.go"] != plainPosts {
		t.Errorf("got:\n%s", files["panel/posts.go"])
	}
	if want := strings.Replace(listOfPosts, "resource.Of[models.Post]()", "Posts{}", 1); files["panel/panel.go"] != want {
		t.Errorf("got:\n%s", files["panel/panel.go"])
	}

	client.Command("wheelhouse:make-resource post").AssertSuccessful().AssertErrorOutputContains("Nothing to change.")
	for name, content := range a.read() {
		if content != files[name] {
			t.Errorf("%s changed:\n%s", name, content)
		}
	}
}

func TestATrimmedResourceStaysTrimmed(t *testing.T) {
	t.Parallel()

	a := newApp(t, map[string]string{
		"panel/panel.go": strings.Replace(listOfPosts, "resource.Of[models.Post](),", `resource.Of[models.Post]().Except("body"),`, 1),
	})
	client := a.client(managing(resource.Of[testapp.Post]().Except("body")))

	client.Command("wheelhouse:make-resource Post").AssertSuccessful().
		AssertErrorOutputContains("Table and Form are written out too: a column left out stays out.")

	written := a.read()["panel/posts.go"]
	for _, want := range []string{"func (Posts) Table() []column.Column {", "func (Posts) Form() layout.Node {", `column.Text("title")`, `field.Text("title").Max(255).Required()`} {
		if !strings.Contains(written, want) {
			t.Errorf("no %s in:\n%s", want, written)
		}
	}
	if strings.Contains(written, "body") {
		t.Errorf("the column left out came back:\n%s", written)
	}
}

func TestATrimThatLeavesNoFormIsRefused(t *testing.T) {
	t.Parallel()

	a := newApp(t, map[string]string{
		"panel/panel.go": strings.Replace(listOfPosts, "resource.Of[models.Post](),", `resource.Of[models.Post]().Except("title", "body", "price"),`, 1),
	})
	before := a.read()
	// What is left is the author, which only the list shows.
	client := a.client(managing(resource.Of[testapp.Post]().Except("title", "body", "price")))

	client.Command("wheelhouse:make-resource Post").AssertFailed().
		AssertErrorOutputContains("has Except or Only, and its form has no field left to write.")
	for name, content := range a.read() {
		if content != before[name] {
			t.Errorf("%s changed:\n%s", name, content)
		}
	}
}

func TestWritingOutAFormThatCouldCreateNothingSaysSo(t *testing.T) {
	t.Parallel()

	a := newApp(t, map[string]string{"models/more.go": "package models\n\ntype Product struct{ ID int64 }\n"})
	client := a.client(managing(resource.Of[testapp.Product]()))

	client.Command("wheelhouse:make-resource Product --form").AssertSuccessful().
		AssertErrorOutputContains("a written form saves a text it leaves out as empty")
}

func TestAddingMethodsLater(t *testing.T) {
	t.Parallel()

	blog := strings.Replace(plainPosts, `"app/models"
)`, `"app/models"
)

func (Posts) Meta() resource.Meta { return resource.Meta{Group: "Blog"} }`, 1)
	a := newApp(t, map[string]string{
		"panel/blog.go":  blog,
		"panel/panel.go": strings.Replace(listOfPosts, "resource.Of[models.Post]()", "Posts{}", 1),
	})
	client := a.client(postsPanel())

	client.Command("wheelhouse:make-resource Post --table").AssertSuccessful().AssertErrorOutputContains("Updated panel/blog.go")

	files := a.read()
	got := files["panel/blog.go"]
	if !strings.Contains(got, `func (Posts) Meta() resource.Meta { return resource.Meta{Group: "Blog"} }`) ||
		!strings.Contains(got, "func (Posts) Table() []column.Column {") || strings.Index(got, "Table()") < strings.Index(got, "Meta()") {
		t.Errorf("got:\n%s", got)
	}
	if _, made := files["panel/posts.go"]; made {
		t.Error("a second Posts was written")
	}

	client.Command("wheelhouse:make-resource Post --table").AssertSuccessful().
		AssertErrorOutputContains("Posts already has Table, so it was left alone.")
}

func TestAResourceWithoutAllowAllGetsAPolicy(t *testing.T) {
	t.Parallel()

	a := newApp(t, nil)
	client := a.client(func(cfg *settings) {
		open(cfg)
		cfg.Resources = []resource.Resource{}
	})

	client.Command("wheelhouse:make-resource Post").AssertSuccessful().
		AssertErrorOutputContains("Nobody may use it until you fill in Policy.")

	want := "// An operation without an ability is refused to everyone.\n" +
		"func (Posts) Policy() policy.Policy {\n\treturn policy.For[testapp.User, models.Post]{\n\t\tAllRecords: true,\n\t}\n}\n"
	if got := a.read()["panel/posts.go"]; !strings.Contains(got, want) || !strings.Contains(got, `"github.com/iz-ahmad/wheelhouse-go/policy"`) {
		t.Errorf("got:\n%s", got)
	}
}

func TestAFileNameGoWouldSkip(t *testing.T) {
	t.Parallel()

	a := newApp(t, map[string]string{"models/more.go": "package models\n\ntype AppWindow struct{ ID int64 }\n\ntype LoadTest struct{ ID int64 }\n"})
	client := a.client(postsPanel())

	client.Command("wheelhouse:make-resource AppWindow").AssertSuccessful()
	client.Command("wheelhouse:make-resource LoadTest").AssertSuccessful()

	files := a.read()
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH = "none", "none"
	ctx.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("package panel\n")), nil }
	for _, name := range []string{"app_windows_resource.go", "load_tests.go"} {
		if _, ok := files["panel/"+name]; !ok {
			t.Errorf("no %s in %v", name, files)
		}
		if built, err := ctx.MatchFile(a.dir, name); !built || err != nil {
			t.Errorf("%s: Go would leave it out: %v", name, err)
		}
	}
}

func TestMakeResourceRefuses(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		files map[string]string
		line  string
		says  string
	}{
		"an unknown model":   {nil, "Pots", `There is no model named Pots in models/. Did you mean Post?`},
		"a path":             {nil, "../Post", "A model's name is one word, such as Post."},
		"a semicolon":        {nil, "Post;", "A model's name is one word, such as Post."},
		"a slash":            {nil, "Post/x", "A model's name is one word, such as Post."},
		"no source":          {map[string]string{"models/post.go": ""}, "Post", "Run this where the application's source is."},
		"screens not loaded": {map[string]string{"models/more.go": "package models\n\ntype Tag struct{ ID int64 }\n"}, "Tag --table", "Run it without --table and --form first."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			a := newApp(t, test.files)
			before := a.read()

			a.client(postsPanel()).Command("wheelhouse:make-resource " + test.line).AssertFailed().AssertErrorOutputContains(test.says)

			after := a.read()
			if len(after) != len(before) {
				t.Errorf("files appeared: %v", after)
			}
			for name, content := range after {
				if content != before[name] {
					t.Errorf("%s changed", name)
				}
			}
		})
	}
}

func TestAListThatCantBeFoundIsSaid(t *testing.T) {
	t.Parallel()

	a := newApp(t, map[string]string{"panel/panel.go": "package panel\n"})

	a.client(postsPanel()).Command("wheelhouse:make-resource Post").AssertSuccessful().
		AssertErrorOutputContains("Put Posts{} in place of resource.Of[models.Post]() in Config.Resources yourself.")

	if _, ok := a.read()["panel/posts.go"]; !ok {
		t.Error("the resource wasn't written")
	}
}
