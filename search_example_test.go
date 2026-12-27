package wheelhouse_test

import (
	"context"
	"os"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/search"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// The code of docs/search.md, so that it compiles and starts.

type Article struct {
	model.Model
	ID       int64
	AuthorID int64
	Title    string  `search:"text,weight=3"`
	Body     *string `search:"text"`
}

type Articles struct{ resource.Base[Article] }

func (Articles) Meta() resource.Meta {
	return resource.Meta{EngineSearch: true}
}

func (Articles) Table() []column.Column {
	return []column.Column{
		column.Text("title").Searchable().Sortable(),
		column.Text("body").Searchable(),
	}
}

type Archive struct{ resource.Base[Article] }

func (Archive) Meta() resource.Meta {
	return resource.Meta{NoGlobalSearch: true}
}

func searchable() laravel.Options {
	return laravel.Options{
		Searchable: []any{Article{}},
	}
}

func retitle(ctx context.Context, author int64, title string) error {
	if _, err := db.Table("articles").WhereEq("author_id", author).Update(ctx, db.Values{"title": title}); err != nil {
		return err
	}

	return search.Sync(ctx, model.Query[Article]().WhereEq("author_id", author))
}

func TestTheSearchGuidesResourceStarts(t *testing.T) {
	t.Parallel()

	panel := wheelhouse.New(func(cfg *settings) {
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{Articles{}}
	})

	testapp.New(t, panel, searchedBy(&engineStub{}, searchable().Searchable...)...)

	_ = retitle
}

// Every Go block of the guide is in this file, ignoring indentation.
func TestTheSearchGuideMatchesTheExamples(t *testing.T) {
	t.Parallel()

	guide, err := os.ReadFile("docs/search.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("search_example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	code := flattened(string(source))

	blocks := strings.Split(string(guide), "```go\n")[1:]
	if len(blocks) == 0 {
		t.Fatal("the guide has no Go examples")
	}
	for _, block := range blocks {
		block, _, _ = strings.Cut(block, "```")
		if !strings.Contains(code, flattened(block)) {
			t.Errorf("not in search_example_test.go:\n%s", block)
		}
	}
}

func flattened(code string) string {
	var kept []string
	for line := range strings.Lines(code) {
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}

	return "\n" + strings.Join(kept, "\n") + "\n"
}
