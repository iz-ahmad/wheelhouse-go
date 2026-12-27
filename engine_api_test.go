package wheelhouse_test

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/search"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// engineStub stands in for a search service: it answers with the keys it holds.
type engineStub struct {
	mu    sync.Mutex
	keys  []string
	err   error
	asked int
}

func (e *engineStub) Search(context.Context, *search.Index, search.Request) (search.Hits, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked++

	return search.Hits{Keys: e.keys}, e.err
}

func (e *engineStub) answer(keys []string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.keys, e.err = keys, err
}

func (e *engineStub) times() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.asked
}

func (*engineStub) Upsert(context.Context, *search.Index, []search.Document) error { return nil }
func (*engineStub) Delete(context.Context, *search.Index, []any) error             { return nil }
func (*engineStub) Flush(context.Context, *search.Index) error                     { return nil }
func (*engineStub) SyncIndex(context.Context, *search.Index) error                 { return nil }
func (*engineStub) DeleteIndex(context.Context, string) (bool, error)              { return false, nil }

// searchedBy runs the application with stub as its Meilisearch.
func searchedBy(stub *engineStub, models ...any) []laraveltest.Option {
	return []laraveltest.Option{
		laraveltest.Env(map[string]string{"SEARCH_ENGINE": "meilisearch"}),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.SearchEngines = map[string]search.Engine{"meilisearch": stub}
			options.Searchable = models
		}),
	}
}

type memo struct {
	model.Model
	ID            int64
	TeamID        int64
	AuthorID      int64
	Title         string `search:"text"`
	PriceAmount   int64
	PriceCurrency string
}

func (memo) TableName() string { return "posts" }

type memos struct{ resource.Base[memo] }

func (memos) Meta() resource.Meta {
	return resource.Meta{Slug: "memos", EngineSearch: true, DefaultSort: "id"}
}

func (memos) Table() []column.Column {
	return []column.Column{column.Text("title").Searchable().Sortable(), column.Number("author_id")}
}

func (memos) Filters() []filter.Filter { return []filter.Filter{filter.NumberRange("author_id")} }

func (memos) Tabs() []tab.Tab {
	return []tab.Tab{tab.All(), tab.Where("first", func(_ context.Context, q *model.Builder[memo]) *model.Builder[memo] {
		return q.WhereEq("author_id", 1)
	})}
}

func (memos) Policy() policy.Policy {
	return policy.For[testapp.User, memo]{
		ViewAny: everyone,
		View:    func(*memo) auth.Ability[testapp.User] { return everyone() },
		Scope: func(_ context.Context, q *model.Builder[memo]) *model.Builder[memo] {
			return q.WhereEq("team_id", 1)
		},
	}
}

type remark struct {
	model.Model
	ID     int64
	PostID int64
	Body   string
	Memo   *memo `model:"belongs_to,foreign_key=post_id"`
}

func (remark) TableName() string { return "comments" }

// searchedMemos is a panel over three memos of the reader's team and one of
// another, with the keys of the three.
func searchedMemos(t *testing.T, stub *engineStub, with ...laraveltest.Option) (*laraveltest.Client, []string) {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{memos{}, resource.Of[remark]()}
	}), append(searchedBy(stub, memo{}), with...)...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value"}
	seed(t, client, &user)
	rows := []*memo{
		{TeamID: 1, AuthorID: 1, Title: "one", PriceCurrency: "USD"},
		{TeamID: 1, AuthorID: 2, Title: "two", PriceCurrency: "USD"},
		{TeamID: 1, AuthorID: 1, Title: "three", PriceCurrency: "USD"},
		{TeamID: 2, AuthorID: 1, Title: "theirs", PriceCurrency: "USD"},
	}
	var keys []string
	for _, row := range rows {
		seed(t, client, row)
		keys = append(keys, strconv.FormatInt(row.ID, 10))
	}
	stub.answer([]string{keys[2], keys[3], keys[0], keys[1]}, nil)

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), keys[:3]
}

func memoTitles(t *testing.T, client *laraveltest.Client, query string) (api.Records, []string) {
	t.Helper()

	got := get[api.Records](t, client, "/resources/memos/records?"+query)
	var titles []string
	for _, record := range got.Data {
		titles = append(titles, *record.Cells["title"].Value)
	}

	return got, titles
}

func TestAnEngineSearchOverHTTP(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client, _ := searchedMemos(t, stub)

	for query, want := range map[string]struct {
		titles []string
		sort   string
	}{
		"search=x":            {[]string{"three", "one", "two"}, ""},
		"search=x&sort=title": {[]string{"one", "three", "two"}, "title"},
		"search=x&tab=first":  {[]string{"three", "one"}, ""},
		"search=x&filter=" + url.QueryEscape("author_id:2.."): {[]string{"two"}, ""},
	} {
		got, titles := memoTitles(t, client, query)
		if !slices.Equal(titles, want.titles) || got.Sort != want.sort || got.SearchFallback {
			t.Errorf("%s: got %v sorted %q, fallback %v, want %v sorted %q", query, titles, got.Sort, got.SearchFallback, want.titles, want.sort)
		}
	}
}

func TestWithoutASearchTheEngineIsLeftAlone(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client, _ := searchedMemos(t, stub)

	got, titles := memoTitles(t, client, "search=%20")

	if !slices.Equal(titles, []string{"one", "two", "three"}) || got.Sort != "id" || stub.times() != 0 {
		t.Errorf("got %v sorted %q, engine asked %d times", titles, got.Sort, stub.times())
	}
}

func TestPickersSearchTheDatabase(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client, keys := searchedMemos(t, stub)

	got := get[api.Options](t, client, "/resources/remarks/options/memo?search=thre")

	if !slices.Equal(got.Options, []api.Choice{{Value: keys[2], Label: "three"}}) || stub.times() != 0 {
		t.Errorf("got %+v, engine asked %d times", got.Options, stub.times())
	}
}

func TestTheReplySaysWhenTheEngineIsDown(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client, _ := searchedMemos(t, stub)
	stub.answer(nil, errors.New("down"))

	got, titles := memoTitles(t, client, "search=thre")

	if !slices.Equal(titles, []string{"three"}) || !got.SearchFallback || got.Sort != "id" {
		t.Errorf("got %v sorted %q, fallback %v", titles, got.Sort, got.SearchFallback)
	}
}

func TestAnEngineErrorIsNeverShown(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client, _ := searchedMemos(t, stub, laraveltest.Env(map[string]string{"APP_DEBUG": "true"}))
	stub.answer(nil, errors.New("couldn't reach http://10.0.0.7:7700/indexes/secret_posts/search with key sk-abc123"))

	body := client.GetJSON("/admin/api/v1/resources/memos/records?search=thre").AssertOK().Body

	for _, leaked := range []string{"10.0.0.7", "secret_posts", "sk-abc123"} {
		if strings.Contains(body, leaked) {
			t.Errorf("the answer holds %q: %s", leaked, body)
		}
	}
}
