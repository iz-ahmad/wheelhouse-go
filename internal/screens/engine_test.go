package screens_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type article struct {
	model.Model
	ID    int64
	Title string `search:"text,weight=3"`
	Slug  string `search:"prefix"`
	Body  string `search:"fulltext"`
	Note  string
	Tag   string `search:"filterable"`
}

type searched struct {
	resource.Base[article]
	columns []string
}

func (s searched) Meta() resource.Meta { return resource.Meta{EngineSearch: true} }

func (s searched) Table() []column.Column {
	out := []column.Column{column.Number("id")}
	for _, name := range s.columns {
		out = append(out, column.Text(name).Searchable())
	}

	return out
}

func buildWith(t *testing.T, engine string, r resource.Resource) (*screens.Screen, error) {
	t.Helper()

	var found problems.List
	built := screens.Build([]resource.Resource{r}, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true, SearchEngine: engine}, &found)
	if err := found.Err(); err != nil {
		return nil, err
	}

	return built[0], nil
}

type plain struct{ resource.Base[article] }

func (plain) Table() []column.Column { return []column.Column{column.Text("title").Searchable()} }

func TestAnEngineIsUsedOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	s, err := buildWith(t, "meilisearch", plain{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Engine != "" || s.NoGlobalSearch {
		t.Errorf("got engine %q and NoGlobalSearch %v for a resource that asked for neither", s.Engine, s.NoGlobalSearch)
	}

	for _, engine := range []string{"meilisearch", "typesense"} {
		s, err := buildWith(t, engine, searched{columns: []string{"title", "slug", "body"}})
		if err != nil {
			t.Fatal(err)
		}
		if s.Engine != engine {
			t.Errorf("got engine %q, want %q", s.Engine, engine)
		}
	}
}

type unlisted struct{ resource.Base[article] }

func (unlisted) Meta() resource.Meta { return resource.Meta{NoGlobalSearch: true} }

func TestAResourceCanStayOutOfGlobalSearch(t *testing.T) {
	t.Parallel()

	s, err := buildWith(t, "", unlisted{})
	if err != nil {
		t.Fatal(err)
	}
	if !s.NoGlobalSearch {
		t.Error("NoGlobalSearch was dropped")
	}
}

func TestTheDatabaseEngineIsOurOwnSearch(t *testing.T) {
	t.Parallel()

	for _, engine := range []string{"database", "discard", ""} {
		s, err := buildWith(t, engine, searched{columns: []string{"title"}})
		if err != nil {
			t.Fatal(err)
		}
		if s.Engine != "" {
			t.Errorf("%q: got engine %q, want our own search", engine, s.Engine)
		}
	}
}

// engineRefused expects startup to say each of wants with this engine.
func engineRefused(t *testing.T, engine string, r resource.Resource, wants ...string) {
	t.Helper()

	_, err := buildWith(t, engine, r)
	if err == nil {
		t.Errorf("%q: nothing was refused", engine)

		return
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", engine, err, want)
		}
	}
}

func TestAnotherEngineIsRefused(t *testing.T) {
	t.Parallel()

	engineRefused(t, "turbopuffer", searched{columns: []string{"title"}},
		"EngineSearch works with meilisearch and typesense, not turbopuffer.",
		"Remove EngineSearch, or change SEARCH_ENGINE.")
}

func TestEverySearchableColumnNeedsATag(t *testing.T) {
	t.Parallel()

	for _, engine := range []string{"meilisearch", "typesense", "database", "discard", ""} {
		engineRefused(t, engine, searched{columns: []string{"title", "note", "tag"}},
			`Add search:"text" to article.Note.`,
			`Add search:"text" to article.Tag.`)
	}
}

func TestEngineSearchNeedsASearchableColumn(t *testing.T) {
	t.Parallel()

	engineRefused(t, "meilisearch", searched{}, "EngineSearch needs a Searchable column.")
}

type textKeyed struct {
	model.Model
	ID    string
	Title string `search:"text"`
}

type byKey struct{ resource.Base[textKeyed] }

func (byKey) Meta() resource.Meta { return resource.Meta{EngineSearch: true} }

func (byKey) Table() []column.Column {
	return []column.Column{column.Text("id").Searchable(), column.Text("title").Searchable()}
}

func TestASearchableKeyIsRefused(t *testing.T) {
	t.Parallel()

	engineRefused(t, "meilisearch", byKey{}, `"id" is the model's key, which a search engine doesn't match as text.`)
}

type documented struct {
	model.Model
	ID    int64
	Title string `search:"text"`
}

type searchedDocument struct {
	Title string `search:"text"`
}

func (documented) SearchDocument(context.Context) (searchedDocument, error) {
	return searchedDocument{}, nil
}

type ofDocuments struct{ resource.Base[documented] }

func (ofDocuments) Meta() resource.Meta { return resource.Meta{EngineSearch: true} }

func (ofDocuments) Table() []column.Column {
	return []column.Column{column.Text("title").Searchable()}
}

func TestASearchDocumentIsRefused(t *testing.T) {
	t.Parallel()

	engineRefused(t, "meilisearch", ofDocuments{}, "SearchDocument", "Remove EngineSearch.")
}
