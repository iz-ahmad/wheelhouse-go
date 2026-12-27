package doctor_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/search"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/doctor"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type Part struct {
	model.Model
	ID     int64
	TeamID int64  `db:",default"`
	Name   string `search:"text"`
}

func (Part) TableName() string { return "categories" }

type Label struct {
	model.Model
	ID   int64
	Name string `search:"text"`
}

func (Label) TableName() string { return "tags" }

func (Label) SearchIndexed(q *model.Builder[Label]) *model.Builder[Label] {
	return q.WhereNe("name", "draft")
}

type engined[T any] struct{ resource.Base[T] }

func (engined[T]) Meta() resource.Meta { return resource.Meta{EngineSearch: true} }

func (engined[T]) Table() []column.Column { return []column.Column{column.Text("name").Searchable()} }

// service stands in for a search service.
type service struct {
	keys []string
	err  error
}

func (s service) Search(context.Context, *search.Index, search.Request) (search.Hits, error) {
	return search.Hits{Keys: s.keys}, s.err
}
func (service) Upsert(context.Context, *search.Index, []search.Document) error { return nil }
func (service) Delete(context.Context, *search.Index, []any) error             { return nil }
func (service) Flush(context.Context, *search.Index) error                     { return nil }
func (service) SyncIndex(context.Context, *search.Index) error                 { return nil }
func (service) DeleteIndex(context.Context, string) (bool, error)              { return false, nil }

func TestTheDoctorLooksAtTheSearchService(t *testing.T) {
	t.Parallel()

	down := errors.New("dial http://10.0.0.7:7700 with key sk-abc123: connection refused")
	unreachable := problem("parts", "the search service didn't answer for doctor_test.Part.", "Check that it's running, and its host and key settings. After adding a Searchable column, run: laravel search:index.")
	for name, tt := range map[string]struct {
		engine     service
		searchable []any
		empty      bool
		resources  []resource.Resource
		want       []doctor.Finding
	}{
		"nothing wrong": {engine: service{keys: []string{"1"}}, searchable: []any{Part{}}, resources: []resource.Resource{engined[Part]{}}},
		"not listed": {engine: service{err: down}, resources: []resource.Resource{engined[Part]{}}, want: []doctor.Finding{
			problem("parts", "EngineSearch is set, but doctor_test.Part isn't searchable.", "List doctor_test.Part{} in Searchable in bootstrap/app.go."),
		}},
		"unreachable": {engine: service{err: down}, searchable: []any{Part{}}, resources: []resource.Resource{engined[Part]{}}, want: []doctor.Finding{unreachable}},
		"an empty index": {searchable: []any{Part{}}, resources: []resource.Resource{engined[Part]{}}, want: []doctor.Finding{
			problem("parts", "the search index holds nothing, but the table has records.", "Run: laravel search:index, then laravel search:import Part."),
		}},
		"an empty table": {searchable: []any{Part{}}, empty: true, resources: []resource.Resource{engined[Part]{}}},
		"records left out": {engine: service{keys: []string{"1"}}, searchable: []any{Label{}}, resources: []resource.Resource{engined[Label]{}}, want: []doctor.Finding{
			warning("labels", "doctor_test.Label has a SearchIndexed method: records it leaves out are found here only when there are too many matches or the engine is down.", ""),
		}},
		"our own search": {engine: service{err: down}, resources: []resource.Resource{resource.Of[Part]()}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := testapp.New(t, wheelhouse.New[testapp.User](),
				laraveltest.Env(map[string]string{"SEARCH_ENGINE": "meilisearch"}),
				laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
					options.SearchEngines = map[string]search.Engine{"meilisearch": tt.engine}
					options.Searchable = tt.searchable
				}))
			if !tt.empty {
				for _, err := range []error{
					model.Create(client.Context(), &Part{TeamID: 1, Name: "saw"}),
					model.Create(client.Context(), &Label{Name: "red"}),
				} {
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			var found problems.List
			built := screens.Build(tt.resources, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true, SearchEngine: "meilisearch"}, &found)
			if err := found.Err(); err != nil {
				t.Fatal(err)
			}
			s := doctor.Subject{Screens: built, User: read[testapp.User](t), App: config.From(client.Context()), Path: "/admin", Open: true}

			got := doctor.Examine(client.Context(), s)

			if !slices.Equal(wrong(got), tt.want) {
				t.Errorf("got  %+v\nwant %+v", wrong(got), tt.want)
			}
			for _, f := range got {
				for _, leaked := range []string{"10.0.0.7", "sk-abc123"} {
					if strings.Contains(f.Where+f.What+f.Fix+f.Detail, leaked) {
						t.Errorf("a finding holds %q: %+v", leaked, f)
					}
				}
			}
		})
	}
}
