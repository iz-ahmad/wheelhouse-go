package runs_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/runs"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// world is what a test changes between asking for a run and doing it.
type world struct {
	closed, noViewAny, noRaise atomic.Bool
	// before runs as the job asks for the resource, ahead of its records.
	before atomic.Pointer[func()]
	// acted runs inside each record's transaction, after the record is raised.
	acted atomic.Pointer[func(ctx context.Context, p *testapp.Product) error]
	// hidden takes the categories out of sight, and scoped is another stock
	// limit for the products' Scope.
	hidden atomic.Bool
	scoped atomic.Int64

	mu      sync.Mutex
	calls   map[string]int
	mailed  map[string]int
	reports []string
}

func (w *world) on(f func(ctx context.Context, p *testapp.Product) error) { w.acted.Store(&f) }

func (w *world) count(of map[string]int, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	of[name]++
}

type below struct{}

type products struct {
	resource.Base[testapp.Product]
	w *world
}

func anyone() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return nil }
}

func (p products) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error {
				if before := p.w.before.Swap(nil); before != nil {
					(*before)()
				}
				if p.w.noViewAny.Load() {
					return auth.Deny("no")
				}

				return nil
			}
		},
		View: func(*testapp.Product) auth.Ability[testapp.User] { return anyone() },
		// What only the request's context holds changes what is in scope.
		Scope: func(ctx context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			limit, set := ctx.Value(below{}).(int64)
			if !set {
				limit = cmp.Or(p.w.scoped.Load(), 1000)
			}

			return q.Where("stock", "<", limit)
		},
	}
}

func (products) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("status"), filter.BelongsTo("category")}
}

type categories struct {
	resource.Base[testapp.Category]
	w *world
}

func (c categories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{
		ViewAny: anyone,
		View:    func(*testapp.Category) auth.Ability[testapp.User] { return anyone() },
		Scope: func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			if c.w.hidden.Load() {
				return q.Where("id", "<", 0)
			}

			return q
		},
	}
}

func (p products) Actions() []action.Action {
	may := func(product *testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error {
			if p.w.noRaise.Load() && strings.HasPrefix(product.Name, "kept") {
				return auth.Deny("This one is kept.")
			}

			return nil
		}
	}
	raise := func(ctx context.Context, product *testapp.Product, _ action.Input) (action.Result, error) {
		p.w.count(p.w.calls, product.Name)
		if _, err := db.Table("products").WhereEq("id", product.ID).Update(ctx, db.Values{"stock": product.Stock + 1}); err != nil {
			return action.Result{}, err
		}
		if acted := p.w.acted.Load(); acted != nil {
			if err := (*acted)(ctx, product); err != nil {
				return action.Result{}, err
			}
		}

		return action.Result{}, nil
	}
	publish := func(ctx context.Context, product *testapp.Product, _ action.Input) (action.Result, error) {
		_, err := db.Table("products").WhereEq("id", product.ID).Update(ctx, db.Values{"status": string(testapp.Live)})

		return action.Result{}, err
	}

	return []action.Action{action.Each("raise", raise).Can(may), action.Each("publish", publish).Can(may)}
}

type notes struct{ resource.Base[testapp.Note] }

func (notes) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Note]{
		ViewAny: anyone, AllRecords: true,
		View:        func(*testapp.Note) auth.Ability[testapp.User] { return anyone() },
		Delete:      func(*testapp.Note) auth.Ability[testapp.User] { return anyone() },
		Restore:     func(*testapp.Note) auth.Ability[testapp.User] { return anyone() },
		ForceDelete: func(*testapp.Note) auth.Ability[testapp.User] { return anyone() },
	}
}

// options gives every test the same tables: on a database server they are
// migrated once for the tests that share it.
func options(panel *wheelhouse.Panel[testapp.User]) laravel.Options {
	o := testapp.Options(panel)
	o.Migrations = append(o.Migrations, db.Migration{Name: "2026_12_30_000000_create_jobs_tables", Run: queue.CreateTables})

	return o
}

type shop struct {
	client  *laraveltest.Client
	w       *world
	runner  *runs.Runner
	screens []*screens.Screen
	user    testapp.User
	// What the next request asks to run.
	ask *asking
}

type asking struct {
	resource, action string
	matching         screens.Matching
	locale           string
	limit            int64
	run              saved.Run
	err              error
}

func start(t *testing.T, with ...laraveltest.Option) shop {
	t.Helper()

	return launch(t, func(*laraveltest.Client) {}, append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase,
	}, with...)...)
}

// launch is start on whatever database the options give it, which prepare
// makes ready.
func launch(t *testing.T, prepare func(*laraveltest.Client), with ...laraveltest.Option) shop {
	t.Helper()

	w := &world{calls: map[string]int{}, mailed: map[string]int{}}
	resources := []resource.Resource{products{w: w}, notes{}, categories{w: w}}
	panel := wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error {
			if w.closed.Load() {
				return auth.Deny("no")
			}

			return nil
		}
		cfg.Resources = resources
	})
	var found problems.List
	built := screens.Build(resources, screens.Options{UserType: reflect.TypeFor[testapp.User]()}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	sh := shop{w: w, screens: built, ask: &asking{}}
	var user testapp.User
	app := options(panel)
	app.Translations = fstest.MapFS{"es.json": {Data: []byte(`{"You may no longer do this.": "Ya no puedes hacer esto."}`)}}
	app.Errors = web.Errors{Report: func(_ context.Context, err error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.reports = append(w.reports, err.Error())
	}}
	with = append([]laraveltest.Option{
		laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
			o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
				route.JSON().Post("/ask", func(r *web.Request) *web.Response {
					ctx := auth.WithUser(r, &user)
					if sh.ask.locale != "" {
						ctx = lang.WithLocale(ctx, sh.ask.locale)
					}
					if sh.ask.limit != 0 {
						ctx = context.WithValue(ctx, below{}, sh.ask.limit)
					}
					r = r.WithContext(ctx)
					i := slices.IndexFunc(sh.screens, func(s *screens.Screen) bool { return s.Slug == sh.ask.resource })
					asked, input, err := sh.screens[i].Ask(r, sh.ask.action, sh.ask.matching)
					if err == nil {
						sh.ask.run, err = sh.runner.Start(r, user.AuthIdentifier(), sh.screens[i], sh.ask.action, sh.ask.matching.Count, asked, input)
					}
					sh.ask.err = err

					return web.JSON("")
				})
			}
		}),
	}, with...)
	sh.client = laraveltest.New(t, app, with...)
	prepare(sh.client)

	user = testapp.User{Name: "Ana", Email: "ana@example.com"}
	if err := model.Create(sh.client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	sh.user = user
	sh.runner = laravel.ServicesOf[*runs.Runner](sh.client.Context())

	return sh
}

// products makes one product for each name, and returns their keys.
func (sh shop) products(t *testing.T, names ...string) []string {
	t.Helper()

	return sh.productsLike(t, testapp.Product{Stock: 1}, names...)
}

// productsLike is products with the stock and category of the one given.
func (sh shop) productsLike(t *testing.T, like testapp.Product, names ...string) []string {
	t.Helper()

	var keys []string
	for _, name := range names {
		p := testapp.Product{
			Name: name, Stock: like.Stock, CategoryID: like.CategoryID, Status: testapp.Draft,
			Price: testapp.Money{Amount: 1, Currency: "EUR"},
		}
		if err := model.Create(sh.client.Context(), &p); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, strconv.FormatInt(p.ID, 10))
	}

	return keys
}

func numbered(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "p" + strconv.Itoa(i+1)
	}

	return out
}

// queue asks for a run of the action over count records, and waits for the test
// to run its job.
func (sh shop) queue(t *testing.T, resource, action string, request screens.Request, count int) (saved.Run, *queuetest.Fake) {
	t.Helper()

	queued := queuetest.New(sh.client)
	return sh.request(t, resource, action, request, count), queued
}

func (sh shop) request(t *testing.T, resource, action string, request screens.Request, count int) saved.Run {
	t.Helper()

	sh.ask.resource, sh.ask.action, sh.ask.matching = resource, action, screens.Matching{Request: request, Count: count}
	sh.client.PostJSON("/ask", nil).AssertOK()
	if sh.ask.err != nil {
		t.Fatal(sh.ask.err)
	}

	return sh.ask.run
}

func job(t *testing.T, queued *queuetest.Fake) runs.Run {
	t.Helper()

	pushed := queued.Pushed[runs.Run]()
	if len(pushed) == 0 {
		t.Fatal("no run was queued")
	}

	return pushed[len(pushed)-1].Job
}

func (sh shop) row(t *testing.T, id int64) saved.Run {
	t.Helper()

	r, err := saved.AnyRun(sh.client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func (sh shop) stocks(t *testing.T) map[string]int64 {
	t.Helper()

	found, err := model.Query[testapp.Product]().Get(sh.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, p := range found {
		out[p.Name] = p.Stock
	}

	return out
}

func (sh shop) raisedOnce(t *testing.T, names ...string) {
	t.Helper()

	stocks := sh.stocks(t)
	for _, name := range names {
		if stocks[name] != 2 {
			t.Errorf("%s has stock %d", name, stocks[name])
		}
	}
}

func refusals(t *testing.T, r saved.Run) []saved.Refusal {
	t.Helper()

	var out []saved.Refusal
	if r.Refusals != "" {
		if err := json.Unmarshal([]byte(r.Refusals), &out); err != nil {
			t.Fatal(err)
		}
	}

	return out
}

func TestARunDoesEveryRecordOnce(t *testing.T) {
	t.Parallel()

	sh := start(t)
	names := numbered(7)
	sh.products(t, names...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 7)
	if run.State != saved.RunWaiting || run.Total != 7 || run.Action != "raise" || run.User != sh.user.AuthIdentifier() {
		t.Fatalf("got %+v", run)
	}

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	sh.raisedOnce(t, names...)
	got := sh.row(t, run.ID)
	if got.State != saved.RunDone || got.Handled != 7 || got.Done != 7 || got.Failed != 0 || got.Input != "" {
		t.Errorf("got %+v", got)
	}
	if left := got.ExpiresAt.Sub(date.Now(sh.client.Context())); left < 6*24*time.Hour || left > 8*24*time.Hour {
		t.Errorf("a report is kept %s", left)
	}
	// Delivered again, it does nothing.
	sh.client.Attempt(job(t, queued)).AssertSucceeded()
	sh.raisedOnce(t, names...)
}

func TestARunResumesWhereItStopped(t *testing.T) {
	t.Parallel()

	sh := start(t, laraveltest.Queue("database"))
	names := numbered(7)
	sh.products(t, names...)
	var died atomic.Bool
	sh.w.on(func(_ context.Context, p *testapp.Product) error {
		if p.Name == "p4" && !died.Swap(true) {
			panic("the worker stops here")
		}

		return nil
	})
	run := sh.request(t, "products", "raise", screens.Request{}, 7)

	sh.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if got := sh.row(t, run.ID); got.State != saved.RunRunning || got.Handled != 3 {
		t.Fatalf("after the worker stopped: %+v", got)
	}
	sh.client.Travel(5 * time.Minute)
	sh.client.Command("queue:work --stop-when-empty").AssertSuccessful()

	sh.raisedOnce(t, names...)
	for _, name := range names {
		want := 1
		if name == "p4" {
			want = 2
		}
		if sh.w.calls[name] != want {
			t.Errorf("%s ran %d times", name, sh.w.calls[name])
		}
	}
	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Handled != 7 || got.Done != 7 {
		t.Errorf("got %+v", got)
	}
}

func TestTwoWorkersNeverShareARecord(t *testing.T) {
	t.Parallel()

	sh := start(t)
	names := numbered(7)
	sh.products(t, names...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 7)
	same := job(t, queued)
	other := func() { sh.client.Attempt(same).AssertSucceeded() }
	sh.w.before.Store(&other)

	sh.client.Attempt(same).AssertSucceeded()

	// The first worker reached p1 after the second had done it, and took it back.
	if sh.w.calls["p1"] != 2 || sh.w.calls["p2"] != 1 {
		t.Errorf("got %v", sh.w.calls)
	}
	sh.raisedOnce(t, names...)
	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Handled != 7 || got.Done != 7 {
		t.Errorf("got %+v", got)
	}
}

func TestARunThatChangesItsOwnFilterReachesAll(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, numbered(12)...)
	run, queued := sh.queue(t, "products", "publish", screens.Request{Filters: []string{"status:draft"}}, 12)

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	left, err := model.Query[testapp.Product]().WhereEq("status", testapp.Draft).Count(sh.client.Context())
	if err != nil || left != 0 {
		t.Errorf("%d are still drafts, %v", left, err)
	}
	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 12 {
		t.Errorf("got %+v", got)
	}
}

func TestARecordMadeWhileARunWaitsIsLeftAlone(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, numbered(3)...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 3)
	sh.products(t, "late")

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	if got := sh.stocks(t)["late"]; got != 1 {
		t.Errorf("the later one has stock %d", got)
	}
	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 3 {
		t.Errorf("got %+v", got)
	}
}

func TestARunNeverTakesMoreThanWasConfirmed(t *testing.T) {
	t.Parallel()

	sh := start(t)
	keys := sh.products(t, "p1", "p2", "p3")
	sh.products(t, "p4")
	ctx := sh.client.Context()
	// Out of the list when asked, and back in it before the job.
	if _, err := db.Table("products").WhereEq("id", keys[1]).Update(ctx, db.Values{"status": string(testapp.Live)}); err != nil {
		t.Fatal(err)
	}
	run, queued := sh.queue(t, "products", "raise", screens.Request{Filters: []string{"status:draft"}}, 3)
	if _, err := db.Table("products").WhereEq("id", keys[1]).Update(ctx, db.Values{"status": string(testapp.Draft)}); err != nil {
		t.Fatal(err)
	}

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	stocks := sh.stocks(t)
	if stocks["p1"] != 2 || stocks["p2"] != 2 || stocks["p3"] != 2 || stocks["p4"] != 1 {
		t.Errorf("got %v", stocks)
	}
	if got := sh.row(t, run.ID); got.Handled != 3 {
		t.Errorf("got %+v", got)
	}
}

func TestStoppingARun(t *testing.T) {
	t.Parallel()

	t.Run("while it waits", func(t *testing.T) {
		t.Parallel()

		sh := start(t)
		sh.products(t, "p1")
		run, queued := sh.queue(t, "products", "raise", screens.Request{}, 1)
		if err := sh.runner.Stop(sh.client.Context(), sh.user.AuthIdentifier(), run.ID); err != nil {
			t.Fatal(err)
		}
		sh.client.Attempt(job(t, queued)).AssertSucceeded()

		if got := sh.row(t, run.ID); got.State != saved.RunStopped || got.Handled != 0 || got.Input != "" || sh.stocks(t)["p1"] != 1 {
			t.Errorf("got %+v", got)
		}
		// Stopping one that is over, again or done, is no error.
		if err := sh.runner.Stop(sh.client.Context(), sh.user.AuthIdentifier(), run.ID); err != nil {
			t.Errorf("stopping it again: %v", err)
		}
		if err := sh.runner.Stop(sh.client.Context(), "999", run.ID); !db.IsNotFound(err) {
			t.Errorf("stopping another's: %v", err)
		}
	})

	t.Run("as a batch starts", func(t *testing.T) {
		t.Parallel()

		sh := start(t)
		sh.products(t, "p1", "p2")
		run, queued := sh.queue(t, "products", "raise", screens.Request{}, 2)
		stop := func() {
			if err := sh.runner.Stop(sh.client.Context(), sh.user.AuthIdentifier(), run.ID); err != nil {
				t.Error(err)
			}
		}
		sh.w.before.Store(&stop)
		sh.client.Attempt(job(t, queued)).AssertSucceeded()

		stocks := sh.stocks(t)
		if got := sh.row(t, run.ID); got.State != saved.RunStopped || got.Handled != 0 || stocks["p1"] != 1 || stocks["p2"] != 1 || sh.w.calls["p1"] != 1 || sh.w.calls["p2"] != 0 {
			t.Errorf("got %+v, %v, %v", got, stocks, sh.w.calls)
		}
	})
}

// Work held for after the commit runs once for each record done, and never for
// one that was rolled back because the run had stopped.
func TestAfterCommitRunsOnceForEachRecord(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, numbered(5)...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 5)
	sh.w.on(func(ctx context.Context, p *testapp.Product) error {
		return db.AfterCommit(ctx, func(ctx context.Context) error {
			sh.w.count(sh.w.mailed, p.Name)
			if p.Name == "p3" {
				return sh.runner.Stop(ctx, sh.user.AuthIdentifier(), run.ID)
			}

			return nil
		})
	})
	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	want := map[string]int{"p1": 1, "p2": 1, "p3": 1}
	if !reflect.DeepEqual(sh.w.mailed, want) {
		t.Errorf("mailed %v", sh.w.mailed)
	}
	if got := sh.row(t, run.ID); got.State != saved.RunStopped || got.Handled != 3 || got.Done != 3 {
		t.Errorf("got %+v", got)
	}
}

func TestARunAsksAgain(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(t *testing.T, sh shop){
		"the panel was closed": func(_ *testing.T, sh shop) { sh.w.closed.Store(true) },
		"the list was closed":  func(_ *testing.T, sh shop) { sh.w.noViewAny.Store(true) },
		"the user is gone": func(t *testing.T, sh shop) {
			if _, err := db.Table("users").WhereEq("id", sh.user.ID).Delete(sh.client.Context()); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := start(t)
			sh.products(t, "p1", "p2")
			run, queued := sh.queue(t, "products", "raise", screens.Request{}, 2)
			change(t, sh)

			sh.client.Attempt(job(t, queued)).AssertSucceeded()

			if got := sh.row(t, run.ID); got.State != saved.RunStopped || got.Problem != "You may no longer do this." || got.Handled != 0 {
				t.Errorf("got %+v", got)
			}
			if stocks := sh.stocks(t); stocks["p1"] != 1 || stocks["p2"] != 1 {
				t.Errorf("got %v", stocks)
			}
		})
	}

	t.Run("for each record", func(t *testing.T) {
		t.Parallel()

		sh := start(t)
		keys := sh.products(t, "p1", "kept one", "p3", "out")
		run, queued := sh.queue(t, "products", "raise", screens.Request{}, 4)
		sh.w.noRaise.Store(true)
		if _, err := db.Table("products").WhereEq("id", keys[3]).Update(sh.client.Context(), db.Values{"stock": 5000}); err != nil {
			t.Fatal(err)
		}

		sh.client.Attempt(job(t, queued)).AssertSucceeded()

		got := sh.row(t, run.ID)
		if got.State != saved.RunDone || got.Done != 2 || got.Refused != 1 || got.Handled != 3 || got.Failed != 0 {
			t.Fatalf("got %+v", got)
		}
		want := []saved.Refusal{{Key: keys[1], Title: "kept one", Message: "This one is kept."}}
		if said := refusals(t, got); !reflect.DeepEqual(said, want) {
			t.Errorf("got %+v", said)
		}
		if stocks := sh.stocks(t); stocks["kept one"] != 1 || stocks["out"] != 5000 {
			t.Errorf("got %v", stocks)
		}
	})
}

func TestARunSpeaksItsUsersLanguage(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, "p1")
	sh.ask.locale = "es"
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 1)
	sh.w.closed.Store(true)

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	if got := sh.row(t, run.ID); got.Problem != "Ya no puedes hacer esto." || got.Locale != "es" {
		t.Errorf("got %+v", got)
	}
}

func TestARunIsRefusedWhenItsQueryDiffers(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, "p1", "p2")
	sh.ask.limit = 500
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 2)

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	got := sh.row(t, run.ID)
	if got.State != saved.RunStopped || got.Problem != "This list can't be prepared in the background. Narrow it and try again." || got.Handled != 0 {
		t.Errorf("got %+v", got)
	}
	if len(sh.w.reports) != 1 || !strings.Contains(sh.w.reports[0], "Scope") {
		t.Errorf("reported %q", sh.w.reports)
	}
}

func TestAFailedRecordDoesntStopTheRun(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, numbered(25)...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 25)
	sh.w.on(func(_ context.Context, p *testapp.Product) error {
		if n, _ := strconv.Atoi(strings.TrimPrefix(p.Name, "p")); n%2 == 1 {
			return errors.New("the mail server said no: secret-host")
		}

		return nil
	})

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	got := sh.row(t, run.ID)
	if got.State != saved.RunDone || got.Done != 12 || got.Failed != 13 || got.Handled != 25 || got.Refused != 0 {
		t.Fatalf("got %+v", got)
	}
	said := refusals(t, got)
	if len(said) != 13 || said[0].Title != "p1" || said[0].Message != "Something went wrong with this record." {
		t.Errorf("got %+v", said)
	}
	if strings.Contains(got.Refusals+got.Problem, "secret-host") {
		t.Errorf("the error shows: %s", got.Refusals)
	}
	if len(sh.w.reports) != 10 || !strings.Contains(sh.w.reports[0], "secret-host") || !strings.Contains(sh.w.reports[0], said[0].Key) {
		t.Errorf("reported %d: %q", len(sh.w.reports), sh.w.reports)
	}
	if stocks := sh.stocks(t); stocks["p1"] != 1 || stocks["p2"] != 2 {
		t.Errorf("got %v", stocks)
	}
}

func TestTenFailuresInARowEndTheRun(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, numbered(15)...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 15)
	sh.w.on(func(context.Context, *testapp.Product) error { return errors.New("broken") })

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	got := sh.row(t, run.ID)
	if got.State != saved.RunFailed || got.Failed != 10 || got.Handled != 10 ||
		got.Problem != "It stopped after 10 records in a row failed. The reason was reported." {
		t.Errorf("got %+v", got)
	}
}

func TestARunQueuesItsNextTurn(t *testing.T) {
	t.Parallel()

	sh := start(t)
	names := numbered(3)
	sh.products(t, names...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 3)
	var slow atomic.Bool
	sh.w.on(func(context.Context, *testapp.Product) error {
		if !slow.Swap(true) {
			sh.client.Travel(3 * time.Minute)
		}

		return nil
	})

	sh.client.Attempt(job(t, queued)).AssertSucceeded()
	if got := sh.row(t, run.ID); got.State != saved.RunRunning || got.Handled != 1 {
		t.Fatalf("got %+v", got)
	}
	if pushed := len(queued.Pushed[runs.Run]()); pushed != 2 {
		t.Fatalf("%d jobs were queued", pushed)
	}
	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	sh.raisedOnce(t, names...)
	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 3 {
		t.Errorf("got %+v", got)
	}
}

// The database queue takes the oldest job first, so a long run has to go to the
// back of it.
func TestALongRunLetsOtherJobsGo(t *testing.T) {
	t.Parallel()

	sh := start(t, laraveltest.Queue("database"))
	sh.products(t, "p1", "p2")
	var slow atomic.Bool
	sh.w.on(func(context.Context, *testapp.Product) error {
		if !slow.Swap(true) {
			sh.client.Travel(3 * time.Minute)
		}

		return nil
	})
	long := sh.request(t, "products", "raise", screens.Request{}, 2)
	short := sh.request(t, "products", "raise", screens.Request{}, 2)

	for range 2 {
		sh.client.Command("queue:work --max-jobs=1").AssertSuccessful()
	}

	if got := sh.row(t, short.ID); got.State != saved.RunDone {
		t.Errorf("the run behind it: %+v", got)
	}
	if got := sh.row(t, long.ID); got.State != saved.RunRunning || got.Handled != 1 {
		t.Errorf("the long one: %+v", got)
	}
	sh.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if got := sh.row(t, long.ID); got.State != saved.RunDone || got.Done != 2 {
		t.Errorf("the long one: %+v", got)
	}
}

func TestARunMayTakeLongerThanADay(t *testing.T) {
	t.Parallel()

	sh := start(t, laraveltest.Queue("database"))
	names := numbered(3)
	sh.products(t, names...)
	sh.w.on(func(context.Context, *testapp.Product) error {
		sh.client.Travel(3 * time.Minute)

		return nil
	})
	run := sh.request(t, "products", "raise", screens.Request{}, 3)

	for range 4 {
		sh.client.Command("queue:work --max-jobs=1").AssertSuccessful()
		sh.client.Travel(9 * time.Hour)
	}

	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 3 {
		t.Errorf("got %+v", got)
	}
	sh.raisedOnce(t, names...)
}

// A filter or a Scope that changes while a run is going must not widen it.
func TestARunStopsWhenItsListChangesHalfway(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		// What keeps the three others out of the run is the filter, or else
		// the Scope, by their stock.
		filtered bool
		stock    int64
		change   func(*world)
	}{
		"a filter can no longer be applied": {filtered: true, stock: 1, change: func(w *world) { w.hidden.Store(true) }},
		"the Scope reads another value":     {stock: 1500, change: func(w *world) { w.scoped.Store(2000) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := start(t)
			ctx := sh.client.Context()
			category := testapp.Category{Name: "c"}
			if err := model.Create(ctx, &category); err != nil {
				t.Fatal(err)
			}
			// One more than a batch holds, with the others just before the last.
			// Made as they are to be: changing hundreds of rows later deadlocks
			// with the tests beside this one on MariaDB and MySQL.
			inside := testapp.Product{Stock: 1, CategoryID: &category.ID}
			others := testapp.Product{Stock: tt.stock}
			if !tt.filtered {
				others.CategoryID = &category.ID
			}
			sh.productsLike(t, inside, numbered(500)...)
			sh.productsLike(t, others, "o1", "o2", "o3")
			sh.productsLike(t, inside, "last")
			var request screens.Request
			if tt.filtered {
				request.Filters = []string{"category:" + strconv.FormatInt(category.ID, 10)}
			}
			run, queued := sh.queue(t, "products", "raise", request, 501)
			sh.w.on(func(_ context.Context, p *testapp.Product) error {
				if p.Name == "p1" {
					tt.change(sh.w)
				}

				return nil
			})

			sh.client.Attempt(job(t, queued)).AssertSucceeded()

			got := sh.row(t, run.ID)
			if got.State != saved.RunStopped || got.Handled != 500 || got.Done != 500 ||
				got.Problem != "The list changed while this was running, so it stopped. What was done stays done." {
				t.Errorf("got %+v", got)
			}
			for _, name := range []string{"o1", "o2", "o3"} {
				if calls := sh.w.calls[name]; calls != 0 {
					t.Errorf("%s was done", name)
				}
			}
			if len(sh.w.reports) != 0 {
				t.Errorf("reported %q", sh.w.reports)
			}
		})
	}
}

// What is trashed after the question may still be wanted back.
func TestARunLeavesWhatWasTrashedAfterItWasAskedFor(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"force-delete", "restore"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := start(t)
			ctx := sh.client.Context()
			var ids []int64
			for _, title := range []string{"late", "a", "b", "c"} {
				note := testapp.Note{Title: title}
				if err := model.Create(ctx, &note); err != nil {
					t.Fatal(err)
				}
				ids = append(ids, note.ID)
			}
			trash := func(ids ...int64) {
				if _, err := db.Table("notes").WhereIn("id", ids).Update(ctx, db.Values{"deleted_at": date.Now(ctx)}); err != nil {
					t.Fatal(err)
				}
			}
			trash(ids[1:]...)
			run, queued := sh.queue(t, "notes", name, screens.Request{Tab: screens.TrashTab}, 3)
			sh.client.Travel(time.Minute)
			trash(ids[0])

			sh.client.Attempt(job(t, queued)).AssertSucceeded()

			if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 3 {
				t.Errorf("got %+v", got)
			}
			thrown, err := db.Table("notes").WhereNotNull("deleted_at").Pluck[string](ctx, "title")
			if err != nil || !slices.Equal(thrown, []string{"late"}) {
				t.Errorf("in the trash: %v, %v", thrown, err)
			}
		})
	}
}

func TestALongReportStaysSmall(t *testing.T) {
	t.Parallel()

	sh := start(t)
	long := strings.Repeat("é", 150)
	var names []string
	for i := range 80 {
		names = append(names, long+strconv.Itoa(i))
	}
	sh.products(t, names...)
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 80)
	sh.w.on(func(context.Context, *testapp.Product) error { return action.Refuse(strings.Repeat("ñ", 300)) })

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	got := sh.row(t, run.ID)
	if got.State != saved.RunDone || got.Refused != 80 {
		t.Fatalf("got %d refused, %s", got.Refused, got.State)
	}
	said := refusals(t, got)
	if len(said) != 50 || len([]rune(said[0].Title)) != 100 || len([]rune(said[0].Message)) != 200 || len(got.Refusals) > 60_000 {
		t.Errorf("got %d refusals of %d bytes", len(said), len(got.Refusals))
	}
}

func TestARunDeletesRestoresAndPurges(t *testing.T) {
	t.Parallel()

	sh := start(t)
	ctx := sh.client.Context()
	for _, title := range []string{"a", "b"} {
		if err := model.Create(ctx, &testapp.Note{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	count := func(where func(q *db.Query) *db.Query) int {
		n, err := where(db.Table("notes")).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return n
	}
	live := func(q *db.Query) *db.Query { return q.WhereNull("deleted_at") }
	all := func(q *db.Query) *db.Query { return q }

	queued := queuetest.New(sh.client)
	for _, step := range []struct {
		action, tab string
		live, all   int
	}{
		{"delete", "", 0, 2},
		{"restore", screens.TrashTab, 2, 2},
		{"delete", "", 0, 2},
		{"force-delete", screens.TrashTab, 0, 0},
	} {
		run := sh.request(t, "notes", step.action, screens.Request{Tab: step.tab}, 2)
		sh.client.Attempt(job(t, queued)).AssertSucceeded()

		if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 2 {
			t.Fatalf("%s: %+v", step.action, got)
		}
		if count(live) != step.live || count(all) != step.all {
			t.Fatalf("after %s: %d live of %d", step.action, count(live), count(all))
		}
	}
}

func TestAFailedRunHidesWhy(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, "p1")
	run, queued := sh.queue(t, "products", "raise", screens.Request{}, 1)
	if err := job(t, queued).Failed(sh.client.Context(), errors.New("password=hunter2")); err != nil {
		t.Fatal(err)
	}

	got := sh.row(t, run.ID)
	if got.State != saved.RunFailed || got.Problem != "It couldn't go on. What was done stays done." || got.Input != "" {
		t.Errorf("got %+v", got)
	}
}

func TestThreeRunsAtATime(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, "p1")
	queuetest.New(sh.client)
	for range saved.MostUnfinished {
		sh.request(t, "products", "raise", screens.Request{}, 1)
	}
	sh.ask.matching = screens.Matching{Count: 1}
	sh.client.PostJSON("/ask", nil).AssertOK()
	if !errors.Is(sh.ask.err, saved.ErrTooMany) {
		t.Errorf("a fourth: %v", sh.ask.err)
	}
}

func TestExpiredRunsAreRemovedBeforeANewOne(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, "p1")
	first, queued := sh.queue(t, "products", "raise", screens.Request{}, 1)
	sh.client.Attempt(job(t, queued)).AssertSucceeded()
	sh.client.Travel(8 * 24 * time.Hour)

	sh.request(t, "products", "raise", screens.Request{}, 1)

	if _, err := saved.AnyRun(sh.client.Context(), first.ID); !db.IsNotFound(err) {
		t.Errorf("the old one: %v", err)
	}
}

func TestClearingRunsIsScheduledOnlyWhenRunsAreQueued(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		connection string
		off        bool
		want       bool
	}{
		"database":   {connection: "database", want: true},
		"redis":      {connection: "redis", want: true},
		"sync":       {connection: "sync"},
		"discard":    {connection: "discard"},
		"turned off": {connection: "database", off: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			panel := wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) { cfg.Actions.Queue = !tt.off })
			client := laraveltest.New(t, options(panel), laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}),
				laraveltest.RefreshDatabase, laraveltest.Queue(tt.connection))
			result := client.Command("schedule:list").AssertSuccessful()
			if tt.want {
				result.AssertOutputContains("wheelhouse.clear-runs")
			} else {
				result.AssertOutputMissing("wheelhouse.clear-runs")
			}
		})
	}
}

func TestARunKeepsToItsExpression(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.products(t, "chair", "chest", "desk")
	run, queued := sh.queue(t, "products", "raise", screens.Request{Where: `{"all":[["name","starts","ch"]]}`}, 2)

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	if got := sh.row(t, run.ID); got.State != saved.RunDone || got.Done != 2 {
		t.Errorf("got %+v", got)
	}
	if got := sh.stocks(t); got["chair"] != 2 || got["chest"] != 2 || got["desk"] != 1 {
		t.Errorf("got %v", got)
	}
}

// What the expression names may be gone by the time the job runs.
func TestARunStopsWhenItsExpressionNoLongerReads(t *testing.T) {
	t.Parallel()

	sh := start(t)
	ctx := sh.client.Context()
	category := testapp.Category{TeamID: 1, Name: "Seats"}
	if err := model.Create(ctx, &category); err != nil {
		t.Fatal(err)
	}
	sh.productsLike(t, testapp.Product{Stock: 1, CategoryID: &category.ID}, "chair", "stool")
	where := `{"all":[["category","any_of","` + strconv.FormatInt(category.ID, 10) + `"]]}`
	run, queued := sh.queue(t, "products", "raise", screens.Request{Where: where}, 2)
	if _, err := db.Table("products").Update(ctx, db.Values{"category_id": nil}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("categories").WhereEq("id", category.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}

	sh.client.Attempt(job(t, queued)).AssertSucceeded()

	got := sh.row(t, run.ID)
	if got.State != saved.RunStopped || got.Problem != "This advanced filter can't be applied. Change it or clear it." || got.Handled != 0 {
		t.Errorf("got %+v", got)
	}
	if got := sh.stocks(t)["chair"]; got != 1 {
		t.Errorf("stock %d", got)
	}
}
