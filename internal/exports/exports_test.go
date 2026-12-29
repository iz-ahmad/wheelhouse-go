package exports_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/sheet"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// switches change what is allowed between asking for an export and writing it.
type switches struct {
	closed, noExport, broken, needsTenant atomic.Bool
	// shown runs as each name is written.
	shown atomic.Pointer[func(ctx context.Context)]
}

type tenant struct{}

type products struct {
	resource.Base[testapp.Product]
	s *switches
}

func (p products) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: anyone,
		Export: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error {
				if p.s.noExport.Load() {
					return auth.Deny("no")
				}

				return nil
			}
		},
		Scope: func(ctx context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			switch {
			case p.s.broken.Load():
				return q.WhereRaw("no_such_column = 1")
			case p.s.needsTenant.Load() && ctx.Value(tenant{}) == nil:
				return nil
			}

			return q.Where("stock", "<", int64(100))
		},
	}
}

func (p products) Table() []column.Column {
	return []column.Column{column.Text("name").Sortable().Display(func(ctx context.Context, value any) string {
		if shown := p.s.shown.Load(); shown != nil {
			(*shown)(ctx)
		}

		return value.(string)
	})}
}

func (products) Filters() []filter.Filter {
	return []filter.Filter{filter.BelongsTo("category")}
}

type categories struct {
	resource.Base[testapp.Category]
}

func (categories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{ViewAny: anyone, AllRecords: true}
}

func anyone() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return nil }
}

type shop struct {
	client *laraveltest.Client
	s      *switches
	screen *screens.Screen
	runner *exports.Runner
	users  []testapp.User
}

// product is changed by its key: on MySQL a search by name locks the rows of
// tests that run alongside.
func (sh shop) product(t *testing.T, name string, values db.Values) {
	t.Helper()

	ctx := sh.client.Context()
	found, err := model.Query[testapp.Product]().WhereEq("name", name).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("products").WhereEq("id", found.ID).Update(ctx, values); err != nil {
		t.Fatal(err)
	}
}

// start has two users and the products chair, desk and a hidden one.
func start(t *testing.T, with ...laraveltest.Option) shop {
	t.Helper()

	s := &switches{}
	panel := wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error {
			if s.closed.Load() {
				return auth.Deny("no")
			}

			return nil
		}
		cfg.Resources = []resource.Resource{products{s: s}, categories{}}
		cfg.Exports.Queue = true
	})
	options := testapp.Options(panel)
	options.Migrations = append(options.Migrations, db.Migration{Name: "2026_12_29_000000_create_jobs_tables", Run: queue.CreateTables})
	options.Translations = fstest.MapFS{"es.json": {Data: []byte(`{"Name": "Nombre", "You may no longer export this.": "Ya no puedes exportar esto."}`)}}
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase, laraveltest.FakeDisk(),
	}, with...)
	client := laraveltest.New(t, options, with...)

	ctx := client.Context()
	users := []testapp.User{{Name: "Ana", Email: "ana@example.com"}, {Name: "Bo", Email: "bo@example.com"}}
	for i := range users {
		if err := model.Create(ctx, &users[i]); err != nil {
			t.Fatal(err)
		}
	}
	for name, stock := range map[string]int64{"chair": 1, "desk": 2, "hidden": 100} {
		p := testapp.Product{Name: name, Stock: stock, Status: testapp.Draft, Price: testapp.Money{Amount: 100, Currency: "EUR"}}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}

	var found problems.List
	built := screens.Build([]resource.Resource{products{s: s}, categories{}}, screens.Options{UserType: reflect.TypeFor[testapp.User]()}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return shop{client: client, s: s, screen: built[0], runner: laravel.ServicesOf[*exports.Runner](ctx), users: users}
}

// as is the context of user's request.
func (sh shop) as(user int) context.Context {
	return auth.WithUser(sh.client.Context(), &sh.users[user])
}

func (sh shop) start(ctx context.Context, user int) (saved.Export, error) {
	return sh.runner.Start(ctx, sh.users[user].AuthIdentifier(), sh.screen, screens.Export{
		Format: sheet.CSV, Columns: []string{"name"}, Request: screens.Request{Sort: "name"},
	})
}

// ask starts an export that waits for the test to run its job.
func (sh shop) ask(t *testing.T, ctx context.Context, user int) saved.Export {
	t.Helper()

	e, err := sh.start(ctx, user)
	if err != nil {
		t.Fatal(err)
	}

	return e
}

func (sh shop) row(t *testing.T, id int64) saved.Export {
	t.Helper()

	e, err := saved.AnyExport(sh.client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return e
}

func (sh shop) file(t *testing.T, path string) string {
	t.Helper()

	content, err := storage.Get(sh.client.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

var path = regexp.MustCompile(`^wheelhouse/exports/[0-9a-f]{32}/list\.csv$`)

func TestAQueuedExportWritesItsFile(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.client.TravelTo(time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC))
	queued := queuetest.New(sh.client)

	e := sh.ask(t, sh.as(0), 0)

	if e.State != saved.Waiting || e.Name != "products-2030-01-02.csv" || !path.MatchString(e.Path) {
		t.Errorf("waiting: %+v", e)
	}
	jobs := queued.Pushed[exports.Run]()
	if len(jobs) != 1 || jobs[0].Job.ID != e.ID {
		t.Fatalf("queued %+v", jobs)
	}
	sh.client.Disk("local").AssertMissing(e.Path)

	sh.client.TravelTo(time.Date(2030, 1, 2, 13, 0, 0, 0, time.UTC))
	sh.client.Attempt(jobs[0].Job).AssertSucceeded()

	got := sh.row(t, e.ID)
	content := sh.file(t, got.Path)
	if content != "Name\r\nchair\r\ndesk\r\n" {
		t.Errorf("file: %q", content)
	}
	if got.State != saved.Ready || got.Done != 2 || got.Total != 2 || got.Size != int64(len(content)) || got.Problem != "" {
		t.Errorf("ready: %+v", got)
	}
	// Kept for a day from when it was ready.
	if want := time.Date(2030, 1, 3, 13, 0, 0, 0, time.UTC); got.ExpiresAt.Sub(want).Abs() > time.Second {
		t.Errorf("expires %v", got.ExpiresAt)
	}
}

func TestAQueuedExportAsksAgain(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]func(t *testing.T, sh shop){
		"the panel closed": func(_ *testing.T, sh shop) { sh.s.closed.Store(true) },
		"the ability gone": func(_ *testing.T, sh shop) { sh.s.noExport.Store(true) },
		"the user deleted": func(t *testing.T, sh shop) {
			if _, err := db.Table("users").WhereEq("id", sh.users[0].ID).Delete(sh.client.Context()); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := start(t)
			queued := queuetest.New(sh.client)
			e := sh.ask(t, sh.as(0), 0)
			tt(t, sh)

			sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

			got := sh.row(t, e.ID)
			if got.State != saved.Failed || got.Problem != "You may no longer export this." {
				t.Errorf("got %+v", got)
			}
			sh.client.Disk("local").AssertMissing(got.Path)
		})
	}
}

func TestAQueuedExportHoldsWhatIsInScopeWhenItRuns(t *testing.T) {
	t.Parallel()

	sh := start(t)
	queued := queuetest.New(sh.client)
	e := sh.ask(t, sh.as(0), 0)
	sh.product(t, "desk", db.Values{"stock": 200})

	sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

	if content := sh.file(t, sh.row(t, e.ID).Path); content != "Name\r\nchair\r\n" {
		t.Errorf("file: %q", content)
	}
}

// A filter the job can no longer apply would leave more in the file than the
// person asked for.
func TestAQueuedExportNeverHoldsMoreThanWasAskedFor(t *testing.T) {
	t.Parallel()

	sh := start(t)
	ctx := sh.client.Context()
	tools := testapp.Category{Name: "tools"}
	if err := model.Create(ctx, &tools); err != nil {
		t.Fatal(err)
	}
	sh.product(t, "chair", db.Values{"category_id": tools.ID})
	queued := queuetest.New(sh.client)
	ask := func() saved.Export {
		e, err := sh.runner.Start(sh.as(0), sh.users[0].AuthIdentifier(), sh.screen, screens.Export{
			Format: sheet.CSV, Columns: []string{"name"},
			Request: screens.Request{Filters: []string{"category:" + strconv.FormatInt(tools.ID, 10)}},
		})
		if err != nil {
			t.Fatal(err)
		}

		return e
	}
	kept := ask()
	sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()
	if content := sh.file(t, sh.row(t, kept.ID).Path); content != "Name\r\nchair\r\n" {
		t.Fatalf("file: %q", content)
	}

	lost := ask()
	if _, err := db.Table("categories").WhereEq("id", tools.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	sh.client.Attempt(queued.Pushed[exports.Run]()[1].Job).AssertSucceeded()

	got := sh.row(t, lost.ID)
	if got.State != saved.Failed || got.Problem != "The list's filters can't be applied as they were. Export again." {
		t.Errorf("got %+v", got)
	}
	sh.client.Disk("local").AssertMissing(got.Path)
}

// A job has none of what the application's middleware puts in a request.
func TestAScopeThatNeedsTheRequestFailsInAJob(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.s.needsTenant.Store(true)
	queued := queuetest.New(sh.client)
	e := sh.ask(t, context.WithValue(sh.as(0), tenant{}, 1), 0)
	job := queued.Pushed[exports.Run]()[0].Job

	sh.client.Attempt(job).AssertFailed()
	if err := job.Failed(sh.client.Context(), errors.New("why")); err != nil {
		t.Fatal(err)
	}

	got := sh.row(t, e.ID)
	if got.State != saved.Failed {
		t.Errorf("got %+v", got)
	}
	sh.client.Disk("local").AssertMissing(got.Path)
}

func TestAQueuedExportSpeaksItsUsersLanguage(t *testing.T) {
	t.Parallel()

	sh := start(t)
	queued := queuetest.New(sh.client)
	written := sh.ask(t, lang.WithLocale(sh.as(0), "es"), 0)
	refused := sh.ask(t, lang.WithLocale(sh.as(1), "es"), 1)
	jobs := queued.Pushed[exports.Run]()

	sh.client.Attempt(jobs[0].Job).AssertSucceeded()
	sh.s.noExport.Store(true)
	sh.client.Attempt(jobs[1].Job).AssertSucceeded()

	if content := sh.file(t, sh.row(t, written.ID).Path); !strings.HasPrefix(content, "Nombre\r\n") {
		t.Errorf("file: %q", content)
	}
	if got := sh.row(t, refused.ID).Problem; got != "Ya no puedes exportar esto." {
		t.Errorf("problem: %q", got)
	}
}

func TestRemovingARunningExportStopsIt(t *testing.T) {
	t.Parallel()

	sh := start(t)
	queued := queuetest.New(sh.client)
	e := sh.ask(t, sh.as(0), 0)
	at, err := storage.From(sh.client.Context()).Path(sh.client.Context(), e.Path)
	if err != nil {
		t.Fatal(err)
	}
	remove := func(context.Context) {
		sh.s.shown.Store(nil)
		// Once the disk has the file open, as it has for most of a long export.
		for started := time.Now(); time.Since(started) < 5*time.Second; time.Sleep(time.Millisecond) {
			if writing, _ := os.ReadDir(filepath.Dir(at)); len(writing) > 0 {
				break
			}
		}
		if err := sh.runner.Remove(sh.client.Context(), sh.users[0].AuthIdentifier(), e.ID); err != nil {
			t.Error(err)
		}
	}
	sh.s.shown.Store(&remove)

	sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()

	if _, err := saved.AnyExport(sh.client.Context(), e.ID); !db.IsNotFound(err) {
		t.Errorf("the row: %v", err)
	}
	sh.client.Disk("local").AssertMissing(e.Path)
}

func TestAFailedExportHidesWhy(t *testing.T) {
	t.Parallel()

	sh := start(t)
	queued := queuetest.New(sh.client)
	e := sh.ask(t, sh.as(0), 0)
	sh.s.broken.Store(true)
	job := queued.Pushed[exports.Run]()[0].Job

	// The error itself goes to the queue, which reports it.
	sh.client.Attempt(job).AssertFailed()
	if err := job.Failed(sh.client.Context(), errors.New("no_such_column")); err != nil {
		t.Fatal(err)
	}

	got := sh.row(t, e.ID)
	if got.State != saved.Failed || got.Problem != "The export couldn't be made. Try again." {
		t.Errorf("got %+v", got)
	}
	sh.client.Disk("local").AssertMissing(got.Path)
}

func TestExportsArePersonal(t *testing.T) {
	t.Parallel()

	sh := start(t)
	queued := queuetest.New(sh.client)
	mine := sh.ask(t, sh.as(0), 0)
	sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()
	ctx := sh.client.Context()

	if err := sh.runner.Remove(ctx, sh.users[1].AuthIdentifier(), mine.ID); !db.IsNotFound(err) {
		t.Errorf("removing another's: %v", err)
	}
	sh.client.Disk("local").AssertExists(mine.Path)

	if err := sh.runner.Remove(ctx, sh.users[0].AuthIdentifier(), mine.ID); err != nil {
		t.Fatal(err)
	}
	sh.client.Disk("local").AssertMissing(mine.Path)
	if _, err := saved.AnyExport(ctx, mine.ID); !db.IsNotFound(err) {
		t.Errorf("the row: %v", err)
	}
}

// A worker killed while it writes leaves the file it was writing, under a name
// only the disk knows.
func TestNothingAWorkerLeftOutlivesItsExport(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(t *testing.T, sh shop, e saved.Export, job exports.Run){
		"removed by its owner": func(t *testing.T, sh shop, e saved.Export, _ exports.Run) {
			if err := sh.runner.Remove(sh.client.Context(), sh.users[0].AuthIdentifier(), e.ID); err != nil {
				t.Fatal(err)
			}
		},
		"failed by the queue": func(t *testing.T, sh shop, _ saved.Export, job exports.Run) {
			if err := job.Failed(sh.client.Context(), errors.New("the worker stopped")); err != nil {
				t.Fatal(err)
			}
		},
		"expired": func(_ *testing.T, sh shop, _ saved.Export, _ exports.Run) {
			sh.client.TravelTo(date.Now(sh.client.Context()).Add(25 * time.Hour))
			sh.client.Attempt(exports.Clear{}).AssertSucceeded()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := start(t)
			ctx := sh.client.Context()
			queued := queuetest.New(sh.client)
			other := sh.ask(t, sh.as(1), 1)
			sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()
			e := sh.ask(t, sh.as(0), 0)
			at, err := storage.From(ctx).Path(ctx, e.Path)
			if err != nil {
				t.Fatal(err)
			}
			left := filepath.Join(filepath.Dir(at), ".laravel-storage-123")
			if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(left, []byte("chair"), 0o600)); err != nil {
				t.Fatal(err)
			}

			end(t, sh, e, queued.Pushed[exports.Run]()[1].Job)

			if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the part of the file: %v", err)
			}
			if name != "expired" {
				sh.client.Disk("local").AssertExists(other.Path)
			}
		})
	}
}

func TestThreeAtATime(t *testing.T) {
	t.Parallel()

	sh := start(t)
	queued := queuetest.New(sh.client)
	for range 3 {
		sh.ask(t, sh.as(0), 0)
	}

	if _, err := sh.start(sh.as(0), 0); !errors.Is(err, saved.ErrTooMany) {
		t.Errorf("a fourth: %v", err)
	}
	if jobs := queued.Pushed[exports.Run](); len(jobs) != 3 {
		t.Errorf("%d queued", len(jobs))
	}
}

func TestExpiredExportsAreCleared(t *testing.T) {
	t.Parallel()

	for name, clear := range map[string]func(t *testing.T, sh shop){
		"by the scheduled job": func(_ *testing.T, sh shop) { sh.client.Attempt(exports.Clear{}).AssertSucceeded() },
		"by the next export":   func(t *testing.T, sh shop) { sh.ask(t, sh.as(1), 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := start(t)
			sh.client.TravelTo(time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC))
			queued := queuetest.New(sh.client)
			e := sh.ask(t, sh.as(0), 0)
			sh.client.Attempt(queued.Pushed[exports.Run]()[0].Job).AssertSucceeded()
			sh.client.Disk("local").AssertExists(e.Path)

			sh.client.TravelTo(time.Date(2030, 1, 2, 13, 0, 0, 0, time.UTC))
			clear(t, sh)

			sh.client.Disk("local").AssertMissing(e.Path)
			if _, err := saved.AnyExport(sh.client.Context(), e.ID); !db.IsNotFound(err) {
				t.Errorf("the row: %v", err)
			}
		})
	}
}

func TestTheWorkerRunsAnExport(t *testing.T) {
	t.Parallel()

	sh := start(t, laraveltest.Queue("database"))
	written := sh.ask(t, sh.as(0), 0)
	if written.State != saved.Waiting {
		t.Fatalf("got %+v", written)
	}
	sh.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if got := sh.row(t, written.ID); got.State != saved.Ready {
		t.Errorf("got %+v", got)
	}

	failing := sh.ask(t, sh.as(0), 0)
	sh.s.broken.Store(true)
	sh.client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if got := sh.row(t, failing.ID); got.State != saved.Failed || got.Problem != "The export couldn't be made. Try again." {
		t.Errorf("got %+v", got)
	}
}

func TestClearingIsScheduledOnlyWithAQueue(t *testing.T) {
	t.Parallel()

	sh := start(t)
	sh.client.Command("schedule:list").AssertSuccessful().AssertOutputContains("wheelhouse.clear-exports")

	options := testapp.Options(wheelhouse.New[testapp.User]())
	without := laraveltest.New(t, options, laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}), laraveltest.RefreshDatabase)
	without.Command("schedule:list").AssertOutputMissing("wheelhouse.clear-exports")
}
