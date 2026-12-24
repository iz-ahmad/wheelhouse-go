package wheelhouse_test

import (
	"strings"
	"testing"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type posts struct{ resource.Base[testapp.Post] }

func (posts) Meta() resource.Meta { return resource.Meta{Slug: "posts", Label: "Posts"} }

type drafts struct{ resource.Base[testapp.Post] }

func (drafts) Meta() resource.Meta { return resource.Meta{Slug: "posts", Label: "Drafts"} }

type spaced struct{ resource.Base[testapp.Post] }

func (spaced) Meta() resource.Meta { return resource.Meta{Slug: "My Posts", Label: "My posts"} }

type unlabelled struct{ resource.Base[testapp.Tag] }

func (unlabelled) Meta() resource.Meta { return resource.Meta{Slug: "tags"} }

type note struct{ Text string }

type notes struct{ resource.Base[note] }

func (notes) Meta() resource.Meta { return resource.Meta{Slug: "notes", Label: "Notes"} }

func withResources(resources ...resource.Resource) *wheelhouse.Panel[testapp.User] {
	return wheelhouse.New(func(cfg *settings) { cfg.Resources = append(cfg.Resources, resources...) })
}

func TestBrokenResourcesAreAllReported(t *testing.T) {
	t.Parallel()

	var missing *drafts
	err := start(nil, withResources(posts{}, drafts{}, spaced{}, notes{}, nil, missing))
	if err == nil {
		t.Fatal("the application started")
	}

	for _, want := range []string{
		"wheelhouse: 5 problems stop the panel from starting:",
		`Config.Resources[1] (wheelhouse_test.drafts): the slug "posts" is already used by wheelhouse_test.posts. Give each resource a slug of its own.`,
		`Config.Resources[2] (wheelhouse_test.spaced): the slug "My Posts" can't be used in a URL. Use lowercase letters, digits and single dashes, such as blog-posts.`,
		"Config.Resources[3] (wheelhouse_test.notes): ",
		"wheelhouse_test.note has no ID field.",
		"Config.Resources[4]: the resource is nil. Remove it, or set it to a resource.",
		"Config.Resources[5]: the resource is nil. Remove it, or set it to a resource.",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error doesn't say %q:\n%v", want, err)
		}
	}
}

func TestAResourceNeedsALabel(t *testing.T) {
	t.Parallel()

	err := start(nil, withResources(unlabelled{}))

	want := `Config.Resources[0] (wheelhouse_test.unlabelled): it has no label. Set Label in Meta, such as "Posts".`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want it to contain %q", err, want)
	}
}

func TestAValidResourceStarts(t *testing.T) {
	t.Parallel()

	if err := start(nil, withResources(posts{})); err != nil {
		t.Fatal(err)
	}
}
