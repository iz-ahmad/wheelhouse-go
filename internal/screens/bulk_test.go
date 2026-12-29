package screens_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/routing"
	"go.laravel.com/search"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// bulk runs a screen's actions over many records, as the endpoints will.
type bulk struct {
	writes
	reported func() []error
	// cancel ends the request that is running.
	cancel func()
}

type sent struct {
	sync.Mutex
	selection screens.Selection
	stop      context.CancelFunc
}

func serveBulk(t *testing.T, resources []resource.Resource, engine ...laraveltest.Option) (bulk, *sent) {
	t.Helper()

	var found problems.List
	options := screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}
	if len(engine) > 0 {
		options.SearchEngine = "meilisearch"
	}
	screen := screens.Build(resources, options, &found)[0]
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var reports []error
	current := &sent{}
	signedIn := func(handle web.Handler) web.Handler {
		return func(r *web.Request) *web.Response {
			ctx, cancel := context.WithCancel(auth.WithUser(r, &testapp.User{ID: 1}))
			current.Lock()
			current.stop = cancel
			current.Unlock()

			return handle(r.WithContext(ctx))
		}
	}
	answered := func(value any, err error) *web.Response {
		var recounted *screens.Recounted
		if errors.As(err, &recounted) {
			return web.JSON(recounted).WithStatus(recounted.StatusCode())
		}
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(value)
	}
	with := append([]laraveltest.Option{laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Errors = web.Errors{Report: func(_ context.Context, err error) {
			mu.Lock()
			defer mu.Unlock()
			reports = append(reports, err)
		}}
		o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
			route.JSON().Post("/bulk/{action}", signedIn(func(r *web.Request) *web.Response {
				a, _ := screen.Action(r.PathValue("action"))

				return answered(screen.RunBulk(r, a, current.selection))
			}))
			route.JSON().Post("/delete", signedIn(func(r *web.Request) *web.Response {
				return answered(screen.DeleteBulk(r, current.selection))
			}))
		}
	}), laraveltest.Env(map[string]string{"APP_DEBUG": "false"})}, engine...)
	client := testapp.New(t, nil, with...)

	return bulk{
		writes: writes{form{client: client, screen: screen}},
		reported: func() []error {
			mu.Lock()
			defer mu.Unlock()

			return slices.Clone(reports)
		},
		cancel: func() {
			current.Lock()
			defer current.Unlock()
			current.stop()
		},
	}, current
}

type runner struct {
	bulk
	sent *sent
}

func bulkOf(t *testing.T, resources []resource.Resource, engine ...laraveltest.Option) runner {
	t.Helper()

	b, s := serveBulk(t, resources, engine...)

	return runner{bulk: b, sent: s}
}

func (r runner) post(path string, sel screens.Selection) *webtest.Response {
	r.sent.selection = sel

	return r.client.PostJSON(path, map[string]any{})
}

func (r runner) over(t *testing.T, name string, sel screens.Selection) screens.Report {
	t.Helper()

	return decode[screens.Report](t, r.post("/bulk/"+name, sel))
}

func keys(keys ...string) screens.Selection { return screens.Selection{Keys: keys} }

func matching(tab string, count int, filters ...string) screens.Selection {
	return screens.Selection{Matching: &screens.Matching{Request: screens.Request{Tab: tab, Filters: filters}, Count: count, Left: count}}
}

func (r runner) put(t *testing.T, product *testapp.Product) string {
	t.Helper()

	return stored(t, r.form, product)
}

func (r runner) named(t *testing.T, names ...string) []string {
	t.Helper()

	var out []string
	for _, name := range names {
		out = append(out, r.put(t, kept(name)))
	}

	return out
}

func (r runner) product(t *testing.T, key string) testapp.Product {
	t.Helper()

	return found[testapp.Product](t, r.writes, key)
}

func sameReport(t *testing.T, got, want screens.Report) {
	t.Helper()

	if len(got.Failures) == 0 {
		got.Failures = nil
	}
	if len(got.Rest) == 0 {
		got.Rest = nil
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// selling renames what it runs on, after what the record's name asks for.
func selling(ran *atomic.Int64, do func(context.Context, *testapp.Product) error) action.EachAction[testapp.Product] {
	return action.Each("sell", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		ran.Add(1)
		if err := model.Update(ctx, p, db.Values{"description": "sold"}); err != nil {
			return action.Result{}, err
		}
		if do != nil {
			return action.Result{}, do(ctx, p)
		}

		return action.Result{}, nil
	}).Can(func(p *testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error {
			if p.Name == "mine" {
				return auth.Deny("Not you.")
			}

			return nil
		}
	})
}

func sold(p testapp.Product) bool { return p.Description != nil && *p.Description == "sold" }

func scopedPolicy() *policy.For[testapp.User, testapp.Product] {
	p := open()
	p.AllRecords = false
	p.Scope = func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return q.WhereEq("active", true)
	}
	p.View = func(product *testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error {
			if product.Name == "secret" {
				return auth.Deny("Not yours to see.")
			}

			return nil
		}
	}

	return p
}

func TestASelectionReportsEachRecord(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	sell := selling(ran, func(_ context.Context, p *testapp.Product) error {
		if p.Name == "shipped" {
			return action.Refuse("It has already shipped.")
		}

		return nil
	}).When(isLive)
	r := bulkOf(t, []resource.Resource{ruled{stocked{actions: []action.Action{sell}, policy: scopedPolicy()}}})
	draft, outside := kept("draft"), kept("outside")
	draft.Status, outside.Active = testapp.Draft, false
	k := r.named(t, "ok", "shipped", "mine", "secret")
	draftKey, outsideKey := r.put(t, draft), r.put(t, outside)

	got := r.over(t, "sell", keys(k[0], draftKey, "9999", outsideKey, k[1], k[2], k[3], k[0]))

	sameReport(t, got, screens.Report{
		Done: 1, NotApplicable: 1, Gone: 2, Handled: 7,
		Failures: []screens.Failure{
			{Key: k[1], Title: "shipped", Message: "It has already shipped."},
			{Key: k[2], Title: "mine", Message: "Not you."},
			{Key: k[3], Message: "Not yours to see."},
		},
	})
	if ran.Load() != 2 {
		t.Errorf("ran %d times", ran.Load())
	}
}

func TestOneFailureUndoesOneRecord(t *testing.T) {
	t.Parallel()

	sell := selling(&atomic.Int64{}, func(_ context.Context, p *testapp.Product) error {
		if p.Name == "second" {
			return action.Refuse("No.")
		}

		return nil
	})
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{sell}}})
	k := r.named(t, "first", "second", "third")

	r.over(t, "sell", keys(k...))

	for i, want := range []bool{true, false, true} {
		if got := sold(r.product(t, k[i])); got != want {
			t.Errorf("record %d: sold %v", i, got)
		}
	}
}

func TestASelectionNeverLeavesTheScope(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	r := bulkOf(t, []resource.Resource{ruled{stocked{actions: []action.Action{selling(ran, nil)}, policy: scopedPolicy()}}})
	mine := r.named(t, "a", "b")
	outside := kept("outside")
	outside.Active = false
	theirs := r.put(t, outside)

	sameReport(t, r.over(t, "sell", keys(theirs)), screens.Report{Gone: 1, Handled: 1})
	r.post("/bulk/sell", matching("", 3)).AssertStatus(http.StatusConflict)
	sameReport(t, r.over(t, "sell", matching("", 2)), screens.Report{Done: 2, Handled: 2})
	if sold(r.product(t, theirs)) || !sold(r.product(t, mine[0])) {
		t.Error("the run left the scope")
	}
}

type drafts struct{ stocked }

func (drafts) Tabs() []tab.Tab {
	return []tab.Tab{
		tab.All(),
		tab.Where("drafts", func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.WhereEq("status", testapp.Draft)
		}),
	}
}

func TestAnActionThatEmptiesItsFilterReachesEveryRecord(t *testing.T) {
	t.Parallel()

	publish := action.Each("publish", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		return action.Result{}, model.Update(ctx, p, db.Values{"status": testapp.Live})
	}).Can(onProduct)
	r := bulkOf(t, []resource.Resource{drafts{stocked{actions: []action.Action{publish}}}})
	for range 250 {
		draft := kept("d")
		draft.Status = testapp.Draft
		r.put(t, draft)
	}

	sel := matching("drafts", 250)
	var parts []int
	for range 10 {
		got := r.over(t, "publish", sel)
		parts = append(parts, got.Done)
		if got.Next == "" {
			break
		}
		sel.Matching.After, sel.Matching.Left = got.Next, sel.Matching.Left-got.Handled
	}

	if !slices.Equal(parts, []int{100, 100, 50}) {
		t.Errorf("parts %v", parts)
	}
	left, err := model.Query[testapp.Product]().WhereEq("status", testapp.Draft).Count(r.client.Context())
	if err != nil || left != 0 {
		t.Errorf("%d drafts left, %v", left, err)
	}
}

func TestAChangedCountAsksAgain(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{selling(ran, nil)}}})
	r.named(t, "a", "b", "c", "d")

	for _, confirmed := range []int{3, 5} {
		res := r.post("/bulk/sell", matching("", confirmed))
		if res.Status != http.StatusConflict || !strings.Contains(res.Body, `"Count":4`) {
			t.Errorf("%d confirmed: got %d %s", confirmed, res.Status, res.Body)
		}
	}
	if ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestARunNeverExceedsWhatWasConfirmed(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{selling(ran, nil)}}})
	k := r.named(t, "a", "b", "c", "d", "e", "f")

	sel := matching("", 3)
	sel.Matching.After, sel.Matching.Left = k[0], 2
	sameReport(t, r.over(t, "sell", sel), screens.Report{Done: 2, Handled: 2})

	sel.Matching.Left = 50
	sameReport(t, r.over(t, "sell", sel), screens.Report{Done: 3, Handled: 3})

	sel.Matching.Left = 0
	sameReport(t, r.over(t, "sell", sel), screens.Report{})
	if ran.Load() != 5 {
		t.Errorf("ran %d times", ran.Load())
	}
}

func TestAnUnexpectedErrorStopsTheRun(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	sell := selling(ran, func(_ context.Context, p *testapp.Product) error {
		if p.Name == "third" {
			return errors.New("the mail server is gone")
		}

		return nil
	})
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{sell}}})
	k := r.named(t, "first", "second", "third", "fourth", "fifth")

	res := r.post("/bulk/sell", keys(k...))
	sameReport(t, decode[screens.Report](t, res), screens.Report{Done: 2, Handled: 2, Stopped: true})
	if strings.Contains(res.Body, "mail") {
		t.Errorf("the error was shown: %s", res.Body)
	}
	if ran.Load() != 3 || !sold(r.product(t, k[1])) || sold(r.product(t, k[2])) {
		t.Errorf("ran %d times", ran.Load())
	}
	if got := r.reported(); len(got) != 1 || !strings.Contains(got[0].Error(), "the mail server is gone") {
		t.Errorf("reported %v", got)
	}
}

func TestANotFoundFromAnActionsOwnReadingIsReported(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	sell := selling(ran, func(_ context.Context, p *testapp.Product) error {
		if p.Name == "second" {
			return &db.NotFoundError{Table: "suppliers"}
		}

		return nil
	})
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{sell}}})
	k := r.named(t, "first", "second", "third")

	sameReport(t, r.over(t, "sell", keys(k...)), screens.Report{Done: 1, Handled: 1, Stopped: true})
	reports := r.reported()
	var missing *db.NotFoundError
	if len(reports) != 1 || !errors.As(reports[0], &missing) || missing.Table != "suppliers" {
		t.Errorf("reported %v", reports)
	}
}

func TestAnAbilityThatAnswersNotFoundFailsItsRecordOnly(t *testing.T) {
	t.Parallel()

	sell := action.Each("sell", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		return action.Result{}, model.Update(ctx, p, db.Values{"description": "sold"})
	}).Can(func(p *testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error {
			if p.Name == "second" {
				return auth.DenyAsNotFound()
			}

			return nil
		}
	})
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{sell}}})
	k := r.named(t, "first", "second", "third")

	sameReport(t, r.over(t, "sell", keys(k...)), screens.Report{Done: 2, Handled: 3, Failures: []screens.Failure{
		{Key: k[1], Title: "second", Message: "This action is unauthorized."},
	}})
	if got := r.reported(); len(got) != 0 {
		t.Errorf("reported %v", got)
	}
}

func TestASlowActionHandsBackTheRest(t *testing.T) {
	t.Parallel()

	var client *laraveltest.Client
	sell := selling(&atomic.Int64{}, func(context.Context, *testapp.Product) error {
		client.Travel(2 * time.Second)

		return nil
	})
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{sell}}})
	client = r.client
	k := r.named(t, "a", "b", "c", "d", "e")

	sameReport(t, r.over(t, "sell", keys(k...)), screens.Report{Done: 3, Handled: 3, Rest: k[3:]})
	sameReport(t, r.over(t, "sell", matching("", 5)), screens.Report{Done: 3, Handled: 3, Next: k[2]})
}

func TestACancelledRequestStopsBetweenRecords(t *testing.T) {
	t.Parallel()

	var r runner
	sell := selling(&atomic.Int64{}, func(_ context.Context, p *testapp.Product) error {
		if p.Name == "second" {
			r.cancel()
		}

		return nil
	})
	r = bulkOf(t, []resource.Resource{stocked{actions: []action.Action{sell}}})
	k := r.named(t, "first", "second", "third")

	r.post("/bulk/sell", keys(k...))

	if !sold(r.product(t, k[0])) || sold(r.product(t, k[1])) || sold(r.product(t, k[2])) {
		t.Error("it went on after the request ended")
	}
	if got := r.reported(); len(got) != 0 {
		t.Errorf("reported %v", got)
	}
}

type tagged struct {
	model.Model
	ID     int64
	TeamID int64
	Name   string `search:"text"`
}

func (tagged) TableName() string { return "categories" }

type engined struct {
	resource.Base[tagged]
	meta    resource.Meta
	actions []action.Action
}

func (e engined) Meta() resource.Meta      { return e.meta }
func (e engined) Actions() []action.Action { return e.actions }
func (engined) Table() []column.Column     { return []column.Column{column.Text("name").Searchable()} }

type downEngine struct{}

var errEngine = errors.New("the engine is down")

func (downEngine) Search(context.Context, *search.Index, search.Request) (search.Hits, error) {
	return search.Hits{}, errEngine
}
func (downEngine) Upsert(context.Context, *search.Index, []search.Document) error { return nil }
func (downEngine) Delete(context.Context, *search.Index, []any) error             { return nil }
func (downEngine) Flush(context.Context, *search.Index) error                     { return nil }
func (downEngine) SyncIndex(context.Context, *search.Index) error                 { return nil }
func (downEngine) DeleteIndex(context.Context, string) (bool, error)              { return false, nil }

func TestMatchingIsRefusedWhenItCannotBeTold(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	poke := action.Each("poke", func(context.Context, *tagged, action.Input) (action.Result, error) {
		ran.Add(1)

		return action.Result{}, nil
	})
	down := bulkOf(t, []resource.Resource{engined{meta: resource.Meta{EngineSearch: true}, actions: []action.Action{poke}}},
		laraveltest.Env(map[string]string{"SEARCH_ENGINE": "meilisearch"}),
		laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
			o.SearchEngines = map[string]search.Engine{"meilisearch": downEngine{}}
			o.Searchable = []any{tagged{}}
		}))
	if err := model.Create(down.client.Context(), &tagged{Name: "acme"}); err != nil {
		t.Fatal(err)
	}
	searching := matching("", 1)
	searching.Matching.Search = "acme"
	refusedWith(t, "down", down.post("/bulk/poke", searching), http.StatusServiceUnavailable, "The search service isn't answering")

	r := bulkOf(t, []resource.Resource{drafts{stocked{actions: []action.Action{selling(ran, nil)}}}})
	r.named(t, "a")
	refusedWith(t, "too many", r.post("/bulk/sell", matching("", 10_001)), http.StatusUnprocessableEntity, "at most 10,000 records at once")
	for what, sel := range map[string]screens.Selection{
		"a filter the list doesn't have": matching("", 1, "nothing:1"),
		"a filter with no value":         matching("", 1, "active"),
		"a value the filter can't take":  matching("", 1, "active:perhaps"),
		"a tab the list doesn't have":    matching("archived", 1),
		"no count":                       matching("", 0),
		"both":                           {Keys: []string{"1"}, Matching: &screens.Matching{Count: 1}},
		"neither":                        {},
		"too many keys":                  {Keys: strings.Split(strings.Repeat("1,", 100)+"2", ",")},
	} {
		res := r.post("/bulk/sell", sel)
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d %s", what, res.Status, res.Body)
		}
	}
	after := matching("", 1)
	after.Matching.After = "one"
	if res := r.post("/bulk/sell", after); res.Status != http.StatusUnprocessableEntity {
		t.Errorf("a key that isn't one: got %d %s", res.Status, res.Body)
	}
	if ran.Load() != 0 {
		t.Errorf("ran %d times", ran.Load())
	}
}

// poking counts how often it ran on a record.
func poking(ran *atomic.Int64) []action.Action {
	return []action.Action{action.Each("poke", func(context.Context, *tagged, action.Input) (action.Result, error) {
		ran.Add(1)

		return action.Result{}, nil
	})}
}

func TestSelectingAllWithoutATotal(t *testing.T) {
	t.Parallel()

	for _, total := range []resource.Total{resource.NoTotal, resource.CappedTotal, resource.CachedTotal} {
		ran := &atomic.Int64{}
		r := bulkOf(t, []resource.Resource{engined{meta: resource.Meta{Total: total}, actions: poking(ran)}})
		for _, name := range []string{"a", "b", "c"} {
			if err := model.Create(r.client.Context(), &tagged{Name: name}); err != nil {
				t.Fatal(err)
			}
		}

		// The count confirmed may be out of date.
		res := r.post("/bulk/poke", matching("", 2))
		if res.Status != http.StatusConflict || !strings.Contains(res.Body, "3") || ran.Load() != 0 {
			t.Errorf("total %d, two confirmed: got %d %s", total, res.Status, res.Body)
		}
		if got := r.over(t, "poke", matching("", 3)); got.Done != 3 || ran.Load() != 3 {
			t.Errorf("total %d: got %+v, ran %d times", total, got, ran.Load())
		}
	}
}

func TestSelectingOverTenThousandIsRefused(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	r := bulkOf(t, []resource.Resource{engined{meta: resource.Meta{Total: resource.NoTotal}, actions: poking(ran)}})
	rows := make([]db.Values, 1000)
	for i := range rows {
		rows[i] = db.Values{"team_id": 1, "name": "acme"}
	}
	for range 10 {
		if err := db.Table("categories").Insert(r.client.Context(), rows...); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Table("categories").Insert(r.client.Context(), rows[0]); err != nil {
		t.Fatal(err)
	}

	// What was confirmed is within the limit, and what matches now isn't.
	refusedWith(t, "10,001 match", r.post("/bulk/poke", matching("", 10_000)), http.StatusUnprocessableEntity, "at most 10,000 records at once")
	if ran.Load() != 0 {
		t.Errorf("ran %d times", ran.Load())
	}
}

func (r runner) total(t *testing.T) int {
	t.Helper()

	list, err := r.screen.List(r.client.Context(), screens.Request{Page: pagination.Page{Number: 1, Size: 10}})
	if err != nil || list.Total == nil {
		t.Fatal(list.Total, err)
	}

	return list.Total.N
}

// What an action writes is its own, so a cached count starts afresh after it.
func TestAnActionStartsTheCountAfresh(t *testing.T) {
	t.Parallel()

	add := action.Each("poke", func(ctx context.Context, record *tagged, _ action.Input) (action.Result, error) {
		return action.Result{}, model.Create(ctx, &tagged{Name: record.Name})
	})
	screen := engined{meta: resource.Meta{Total: resource.CachedTotal, Count: true}, actions: []action.Action{add}}
	r := bulkOf(t, []resource.Resource{screen})
	first := tagged{Name: "a"}
	if err := model.Create(r.client.Context(), &first); err != nil {
		t.Fatal(err)
	}
	if got := r.total(t); got != 1 {
		t.Fatalf("counted %d", got)
	}

	r.over(t, "poke", keys(strconv.FormatInt(first.ID, 10)))

	if got := r.total(t); got != 2 {
		t.Errorf("counted %d after the action", got)
	}
}

func TestASingleActionRefusesASelection(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	r := bulkOf(t, []resource.Resource{stocked{actions: []action.Action{selling(ran, nil).Single()}}})
	k := r.named(t, "a")

	for _, sel := range []screens.Selection{keys(k...), matching("", 1)} {
		refusedWith(t, "single", r.post("/bulk/sell", sel), http.StatusUnprocessableEntity, "one record at a time")
	}
	if ran.Load() != 0 {
		t.Error("it ran")
	}
}

type shelved struct {
	resource.Base[testapp.Category]
	meta resource.Meta
}

func (s shelved) Meta() resource.Meta { return s.meta }

func TestDeletingASelection(t *testing.T) {
	t.Parallel()

	r := bulkOf(t, []resource.Resource{shelved{}})
	used, free := &testapp.Category{Name: "Lamps"}, &testapp.Category{Name: "Empty"}
	categories(t, r.writes, used, free)
	if err := model.Create(r.client.Context(), &testapp.Part{Name: "p", CategoryID: used.ID, Qty: 1}); err != nil {
		t.Fatal(err)
	}

	got := decode[screens.Report](t, r.post("/delete", keys(strconvKey(used.ID), strconvKey(free.ID), "9999")))

	sameReport(t, got, screens.Report{Done: 1, Gone: 1, Handled: 3, Failures: []screens.Failure{
		{Key: strconvKey(used.ID), Title: "Lamps", Message: "Other records use this one, so it can't be deleted."},
	}})
	if count, err := model.Query[testapp.Category]().Count(r.client.Context()); err != nil || count != 1 {
		t.Errorf("%d categories, %v", count, err)
	}
}

// A second application in one test would wait on the first one's locks.
func TestDeletingASelectionCanBeTurnedOff(t *testing.T) {
	t.Parallel()

	kept := bulkOf(t, []resource.Resource{shelved{meta: resource.Meta{NoBulkDelete: true}}})
	one := &testapp.Category{Name: "one"}
	categories(t, kept.writes, one)
	kept.post("/delete", keys(strconvKey(one.ID))).AssertNotFound()
}
