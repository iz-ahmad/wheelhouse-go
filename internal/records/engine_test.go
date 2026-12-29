package records_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/search"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// shelf is a category that a search engine keeps an index of.
type shelf struct {
	model.Model
	ID     int64
	TeamID int64
	Name   string `search:"text,weight=3"`
}

func (shelf) TableName() string { return "categories" }

type handle struct {
	model.Model
	ID   string
	Name string `search:"text"`
}

type device struct {
	model.Model
	ID   uuid.UUID
	Name string `search:"prefix"`
}

var errDown = errors.New("the engine is down")

// fakeEngine answers every search with the keys it holds.
type fakeEngine struct {
	mu     sync.Mutex
	keys   []string
	err    error
	during func(context.Context) error
	asked  []search.Request
}

func (f *fakeEngine) Search(ctx context.Context, _ *search.Index, request search.Request) (search.Hits, error) {
	f.mu.Lock()
	f.asked = append(f.asked, request)
	keys, err, during := f.keys, f.err, f.during
	f.mu.Unlock()
	if during != nil {
		err = during(ctx)
	}

	return search.Hits{Keys: keys}, err
}

func (f *fakeEngine) Upsert(context.Context, *search.Index, []search.Document) error { return nil }
func (f *fakeEngine) Delete(context.Context, *search.Index, []any) error             { return nil }
func (f *fakeEngine) Flush(context.Context, *search.Index) error                     { return nil }
func (f *fakeEngine) SyncIndex(context.Context, *search.Index) error                 { return nil }
func (f *fakeEngine) DeleteIndex(context.Context, string) (bool, error)              { return false, nil }

type searching struct {
	*laraveltest.Client
	engine   *fakeEngine
	mu       sync.Mutex
	reported []error
}

func (s *searching) reports() []error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.reported)
}

func withEngine(t *testing.T, name string) *searching {
	t.Helper()

	s := &searching{engine: &fakeEngine{}}
	s.Client = testapp.New(t, nil,
		laraveltest.Env(map[string]string{"SEARCH_ENGINE": name}),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.SearchEngines = map[string]search.Engine{name: s.engine}
			options.Searchable = []any{shelf{}, handle{}, device{}, tagged{}}
			options.Errors = web.Errors{Report: func(_ context.Context, err error) {
				s.mu.Lock()
				defer s.mu.Unlock()
				s.reported = append(s.reported, err)
			}}
		}))

	return s
}

// shelves creates a category of each name and returns their keys, which a
// shared test database doesn't start from 1.
func shelves(t *testing.T, s *searching, team int64, names ...string) []string {
	t.Helper()

	var keys []string
	for _, name := range names {
		category := shelf{TeamID: team, Name: name}
		if err := model.Create(s.Context(), &category); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, strconv.FormatInt(category.ID, 10))
	}

	return keys
}

func ownTeam(query any) any {
	return query.(*model.Builder[shelf]).WhereEq("team_id", 1).OrWhereEq("id", -1)
}

func unionScope(query any) any {
	return query.(*model.Builder[shelf]).WhereEq("team_id", 1).Union(model.Query[shelf]().WhereEq("name", "nothing"))
}

func asking(change func(*records.Query)) records.Query {
	q := records.Query{
		Scope: ownTeam, Columns: []string{"name"}, Search: "ac", SearchIn: []string{"name"}, Engine: "meilisearch",
		Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 10},
	}
	if change != nil {
		change(&q)
	}

	return q
}

type read struct {
	names            []string
	total            int
	more             bool
	ranked, fallback bool
}

// found lists T and reads what a test compares. A total of -1 wasn't counted.
func found[T any](t *testing.T, ctx context.Context, q records.Query) read {
	t.Helper()

	page, err := records.Of[T]().List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	out := read{total: -1, more: page.More, ranked: page.Ranked, fallback: page.Fallback}
	if page.Total != nil {
		out.total = page.Total.N
	}
	for _, record := range page.Records {
		out.names = append(out.names, reflect.ValueOf(record).Elem().FieldByName("Name").String())
	}

	return out
}

func expect(t *testing.T, what string, got, want read) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %+v, want %+v", what, got, want)
	}
}

func TestCandidatesNeverLeaveTheScope(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	own := shelves(t, s, 1, "acme one")
	theirs := shelves(t, s, 2, "acme two", "acme three")
	s.engine.keys = []string{theirs[0], own[0], theirs[1], "999999"}

	for name, scope := range map[string]records.Scope{"an OrWhere": ownTeam, "a union": unionScope} {
		for _, ranked := range []bool{false, true} {
			got := found[shelf](t, s.Context(), asking(func(q *records.Query) { q.Scope, q.ByRank = scope, ranked }))

			expect(t, name, got, read{names: []string{"acme one"}, total: 1, ranked: ranked})
		}
	}
}

// An engine limits how many words the start of a word can mean, and an index
// can be behind, so finding nothing isn't the last word.
func TestAnEmptyAnswerIsCheckedAgainstTheDatabase(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	shelves(t, s, 1, "acme", "other")
	shelves(t, s, 2, "acme theirs")

	for _, ranked := range []bool{false, true} {
		got := found[shelf](t, s.Context(), asking(func(q *records.Query) { q.ByRank = ranked }))

		expect(t, "no keys", got, read{names: []string{"acme"}, total: 1})
	}
	got := found[shelf](t, s.Context(), asking(func(q *records.Query) { q.Search = "zebra" }))

	expect(t, "nothing anywhere", got, read{total: 0})
	if reports := s.reports(); len(reports) != 0 {
		t.Errorf("reported %v", reports)
	}
}

// foreign are 1,000 keys that no record of the test has.
func foreign() []string {
	out := make([]string, 1000)
	for i := range out {
		out[i] = strconv.Itoa(1_000_000_000 + i)
	}

	return out
}

func TestAFullAnswerStillFindsWhatTheUserMaySee(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	var names []string
	for i := range 10 {
		names = append(names, "ac "+strconv.Itoa(i))
	}
	shelves(t, s, 1, names...)
	typo := shelves(t, s, 1, "a typo away")
	shelves(t, s, 2, "ac theirs")
	s.engine.keys = append(foreign()[:999], typo[0])

	got := found[shelf](t, s.Context(), asking(func(q *records.Query) { q.ByRank, q.Page.Size = true, 20 }))

	expect(t, "a full answer", got, read{names: append(slices.Clone(names), "a typo away"), total: 11})
}

func TestTheBestMatchComesFirst(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	k := shelves(t, s, 1, "one", "two", "three", "four", "five")
	s.engine.keys = []string{k[2], k[4], k[0], k[3], k[1]}
	page := func(number int, ranked, skip bool) read {
		return found[shelf](t, s.Context(), asking(func(q *records.Query) {
			q.ByRank, q.Page = ranked, pagination.Page{Number: number, Size: 2}
			if skip {
				q.Total = records.None
			}
		}))
	}

	expect(t, "page 1", page(1, true, false), read{names: []string{"three", "five"}, total: 5, more: true, ranked: true})
	expect(t, "page 2", page(2, true, false), read{names: []string{"one", "four"}, total: 5, more: true, ranked: true})
	expect(t, "page 3", page(3, true, false), read{names: []string{"two"}, total: 5, ranked: true})
	expect(t, "past the end", page(9, true, false), read{total: 5, ranked: true})
	expect(t, "without a total", page(2, true, true), read{names: []string{"one", "four"}, total: -1, more: true, ranked: true})
	expect(t, "a chosen sort", page(1, false, false), read{names: []string{"one", "two"}, total: 5, more: true})
}

func TestAStaleIndexShowsNoGhosts(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	k := shelves(t, s, 1, "one", "two", "three")
	s.engine.keys = []string{"999901", "999902", k[1], "999903", k[2], k[0]}

	for _, ranked := range []bool{false, true} {
		got := found[shelf](t, s.Context(), asking(func(q *records.Query) { q.ByRank, q.Page.Size = ranked, 2 }))

		want := read{names: []string{"one", "two"}, total: 3, more: true}
		if ranked {
			want = read{names: []string{"two", "three"}, total: 3, more: true, ranked: true}
		}
		expect(t, "deleted records", got, want)
	}
}

func TestTextAndUUIDKeysKeepTheirRank(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	for key, name := range map[string]string{"abc": "lower", "ABC": "upper", "zz": "other"} {
		if err := model.Create(s.Context(), &handle{ID: key, Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	first, second := uuid.MustParse("00000000-0000-7000-8000-000000000001"), uuid.MustParse("00000000-0000-7000-8000-000000000002")
	for key, name := range map[uuid.UUID]string{first: "first", second: "second"} {
		if err := model.Create(s.Context(), &device{ID: key, Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	ranked := func(q *records.Query) { q.Scope, q.ByRank = records.Everything, true }

	s.engine.keys = []string{"ABC", "zz", "abc"}
	expect(t, "text keys", found[handle](t, s.Context(), asking(ranked)),
		read{names: []string{"upper", "other", "lower"}, total: 3, ranked: true})

	s.engine.keys = []string{second.String(), first.String()}
	expect(t, "uuid keys", found[device](t, s.Context(), asking(ranked)),
		read{names: []string{"second", "first"}, total: 2, ranked: true})
}

func TestTabsAndFiltersNarrowCandidates(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	k := shelves(t, s, 1, "one", "two", "three")
	s.engine.keys = []string{k[2], k[1], k[0]}
	tab := func(query any) any { return query.(*model.Builder[shelf]).WhereNe("name", "two") }

	for _, ranked := range []bool{false, true} {
		got := found[shelf](t, s.Context(), asking(func(q *records.Query) {
			q.ByRank, q.Narrow = ranked, tab
			q.Matches = []records.Match{{Column: "name", In: []any{"three", "two"}}}
		}))

		expect(t, "a tab and a filter", got, read{names: []string{"three"}, total: 1, ranked: ranked})
	}
}

func TestADeadEngineFallsBack(t *testing.T) {
	t.Parallel()

	slow := func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}
	for name, tt := range map[string]struct {
		break_ func(*fakeEngine)
		want   error
	}{
		"an error":       {func(f *fakeEngine) { f.err = errDown }, errDown},
		"too slow":       {func(f *fakeEngine) { f.during = slow }, context.DeadlineExceeded},
		"a key it can't": {func(f *fakeEngine) { f.keys = []string{"not a number"} }, strconv.ErrSyntax},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := withEngine(t, "meilisearch")
			shelves(t, s, 1, "acme", "other")
			tt.break_(s.engine)
			before := date.Now(s.Context())

			got := found[shelf](t, s.Context(), asking(func(q *records.Query) { q.ByRank = true }))

			expect(t, name, got, read{names: []string{"acme"}, total: 1, fallback: true})
			if took := date.Now(s.Context()).Sub(before); took > 3*time.Second {
				t.Errorf("took %s", took)
			}
			if reports := s.reports(); len(reports) != 1 || !errors.Is(reports[0], tt.want) {
				t.Errorf("got the reports %v, want one of %v", reports, tt.want)
			}
		})
	}
}

func TestAReaderWhoLeavesIsNotAFailure(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	shelves(t, s, 1, "acme")
	ctx, cancel := context.WithCancel(s.Context())
	defer cancel()
	s.engine.during = func(ctx context.Context) error {
		cancel()
		<-ctx.Done()

		return ctx.Err()
	}

	_, err := records.Of[shelf]().List(ctx, asking(nil))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want the cancellation", err)
	}
	if reports := s.reports(); len(reports) != 0 {
		t.Errorf("reported %v", reports)
	}
}

func TestTheEngineIsAskedForShownColumnsOnly(t *testing.T) {
	t.Parallel()

	for engine, want := range map[string]map[string]any{
		"meilisearch": {"matchingStrategy": "all", "attributesToSearchOn": []string{"name"}, "attributesToRetrieve": []string{"id"}},
		// Typesense looks at only a few of the words a prefix can mean unless told.
		"typesense": {"drop_tokens_threshold": 0, "max_candidates": 10000, "include_fields": "id", "query_by": "name", "query_by_weights": "3"},
	} {
		s := withEngine(t, engine)

		found[shelf](t, s.Context(), asking(func(q *records.Query) { q.Engine = engine }))

		if len(s.engine.asked) != 1 {
			t.Fatalf("%s: asked %d times", engine, len(s.engine.asked))
		}
		asked := s.engine.asked[0]
		if asked.Terms != "ac" || asked.Limit != 1000 || asked.Offset != 0 || !reflect.DeepEqual(asked.Options, want) {
			t.Errorf("%s: asked for %q, %d from %d, with %#v", engine, asked.Terms, asked.Limit, asked.Offset, asked.Options)
		}
	}
}

// A column the index doesn't know has to show up here, as it would in a search.
func TestTheIndexIsProbedAsAListSearches(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	s.engine.keys = []string{"1"}

	held, err := records.Of[shelf]().Indexed(s.Context(), "meilisearch", []string{"name"})

	if !held || err != nil || len(s.engine.asked) != 1 {
		t.Fatalf("got %v and %v, asked %d times", held, err, len(s.engine.asked))
	}
	asked := s.engine.asked[0]
	if asked.Terms != "" || asked.Limit != 1 || !reflect.DeepEqual(asked.Options["attributesToSearchOn"], []string{"name"}) {
		t.Errorf("asked for %q, %d, with %#v", asked.Terms, asked.Limit, asked.Options)
	}
}

func TestWithoutASearchOrAnEngineNothingIsAsked(t *testing.T) {
	t.Parallel()

	s := withEngine(t, "meilisearch")
	shelves(t, s, 1, "acme", "other")

	for name, change := range map[string]func(*records.Query){
		"no engine": func(q *records.Query) { q.Engine = "" },
		"no search": func(q *records.Query) { q.Search, q.ByRank = "", true },
	} {
		got := found[shelf](t, s.Context(), asking(change))

		if got.ranked || got.fallback {
			t.Errorf("%s: got %+v", name, got)
		}
	}
	if len(s.engine.asked) != 0 {
		t.Errorf("asked the engine %d times", len(s.engine.asked))
	}
}
