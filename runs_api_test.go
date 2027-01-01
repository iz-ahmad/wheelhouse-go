package wheelhouse_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/runs"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type restocked struct {
	resource.Base[testapp.Product]
	closed *atomic.Bool
}

func (r restocked) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Allow(!r.closed.Load()) }
		},
		View:       func(*testapp.Product) auth.Ability[testapp.User] { return everyone() },
		Delete:     func(*testapp.Product) auth.Ability[testapp.User] { return everyone() },
		AllRecords: true,
	}
}

func (restocked) Actions() []action.Action {
	may := func(*testapp.Product) auth.Ability[testapp.User] { return everyone() }
	restock := func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		_, err := db.Table("products").WhereEq("id", p.ID).Update(ctx, db.Values{"stock": p.Stock + 1})

		return action.Result{}, err
	}

	return []action.Action{
		action.Each("restock", restock).Form(field.Text("note").Required()).Can(may),
		action.Each("here", restock).NoQueue().Can(may),
	}
}

type runShop struct {
	client *laraveltest.Client
	user   testapp.User
	closed *atomic.Bool
}

const (
	overAPage  = 10_001
	queueRoute = "/admin/api/v1/resources/products/actions/restock/queue"
	myRuns     = "/admin/api/v1/runs"
)

// restocking is a panel with that many products, on a queue a worker reads.
func restocking(t *testing.T, products int, configure func(*settings), with ...laraveltest.Option) runShop {
	t.Helper()

	closed := &atomic.Bool{}
	if len(with) == 0 {
		with = []laraveltest.Option{laraveltest.Queue("database")}
	}
	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{restocked{closed: closed}}
		if configure != nil {
			configure(cfg)
		}
	}, with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	seed(t, client, &user)

	ctx := client.Context()
	for from := 0; from < products; from += 500 {
		rows := make([]db.Values, 0, 500)
		for i := from; i < min(from+500, products); i++ {
			rows = append(rows, db.Values{
				"name": "p" + strconv.Itoa(i), "status": "draft", "price_amount": 1, "price_currency": "EUR",
				"stock": 1, "active": true, "cost_note": "", "created_at": date.Now(ctx), "updated_at": date.Now(ctx),
			})
		}
		if err := db.Table("products").Insert(ctx, rows...); err != nil {
			t.Fatal(err)
		}
	}

	return runShop{client: client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), user: user, closed: closed}
}

func over(count int) map[string]any {
	return map[string]any{"note": "spring", "_matching": map[string]any{"count": count, "left": count}}
}

func (sh runShop) listed(t *testing.T) []api.Run {
	t.Helper()

	return get[api.Runs](t, sh.client, "/runs").Runs
}

// kept saves a run of the user's as a job would have left it.
func (sh runShop) kept(t *testing.T, user string, r saved.Run) saved.Run {
	t.Helper()

	r.Resource, r.Action, r.Locale = "products", "restock", "en"
	if r.State == "" {
		r.State = saved.RunWaiting
	}
	out, err := saved.AddRun(sh.client.Context(), user, r)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func TestALargeRunIsQueued(t *testing.T) {
	t.Parallel()

	sh := restocking(t, overAPage, nil)
	queued := queuetest.New(sh.client)
	if meta := get[api.Meta](t, sh.client, "/meta"); meta.Tasks {
		t.Error("the menu has Background tasks before there is one")
	}

	res := sh.client.PostJSON(queueRoute, over(overAPage)).AssertStatus(http.StatusAccepted)
	asked := decode[api.Run](t, res)
	if asked.State != "waiting" || asked.Total != overAPage || asked.Label != "Products" || asked.ActionLabel != "Restock" || asked.Slow {
		t.Fatalf("got %+v", asked)
	}
	jobs := queued.Pushed[runs.Run]()
	if len(jobs) != 1 {
		t.Fatalf("queued %d jobs", len(jobs))
	}

	sh.client.Attempt(jobs[0].Job).AssertSucceeded()

	got := sh.listed(t)
	if len(got) != 1 || got[0].State != "done" || got[0].Done != overAPage || got[0].Handled != overAPage {
		t.Fatalf("got %+v", got)
	}
	left, err := db.Table("products").WhereEq("stock", 1).Count(sh.client.Context())
	if err != nil || left != 0 {
		t.Errorf("%d were not restocked, %v", left, err)
	}
	if meta := get[api.Meta](t, sh.client, "/meta"); !meta.Tasks {
		t.Error("the menu has no Background tasks")
	}
}

func TestQueueingNeedsAWorkersQueue(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		connection string
		off        bool
		most       int
	}{
		"database":   {connection: "database", most: 100_000},
		"redis":      {connection: "redis", most: 100_000},
		"sync":       {connection: "sync", most: 10_000},
		"discard":    {connection: "discard", most: 10_000},
		"turned off": {connection: "database", off: true, most: 10_000},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sh := restocking(t, 1, func(cfg *settings) { cfg.Actions.Queue = !tt.off }, laraveltest.Queue(tt.connection))

			list := get[api.Resource](t, sh.client, "/resources/products")
			if list.MostMatching != tt.most {
				t.Errorf("most_matching is %d", list.MostMatching)
			}
			queueable := map[string]bool{}
			for _, a := range list.Actions {
				queueable[a.Name] = a.Queue
			}
			if queueable["restock"] != (tt.most > 10_000) || queueable["here"] {
				t.Errorf("got %v", queueable)
			}
			if tt.most == 10_000 {
				sh.client.PostJSON(queueRoute, over(overAPage)).AssertStatus(http.StatusNotFound)
			}
		})
	}
}

func TestAnActionThatStaysOffTheQueue(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)

	sh.client.PostJSON("/admin/api/v1/resources/products/actions/here/queue", over(overAPage)).AssertStatus(http.StatusNotFound)
}

func TestQueueingChecksTheForm(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)
	queued := queuetest.New(sh.client)
	body := over(overAPage)
	delete(body, "note")

	res := sh.client.PostJSON(queueRoute, body).AssertStatus(http.StatusUnprocessableEntity)

	if !strings.Contains(res.Body, `"note"`) || len(sh.listed(t)) != 0 || len(queued.Pushed[runs.Run]()) != 0 {
		t.Errorf("got %s", res.Body)
	}
}

func TestQueueingCountsAgain(t *testing.T) {
	t.Parallel()

	sh := restocking(t, overAPage, nil)

	res := sh.client.PostJSON(queueRoute, over(overAPage+1)).AssertStatus(http.StatusConflict)
	if got := decode[api.Recounted](t, res); got.Count != overAPage {
		t.Errorf("got %+v", got)
	}
	for name, body := range map[string]map[string]any{
		"a page's worth":  over(10_000),
		"a selection":     {"note": "x", "_keys": []string{"1"}},
		"nothing":         {"note": "x"},
		"over 100,000":    over(100_001),
		"an unknown view": {"note": "x", "_matching": map[string]any{"count": overAPage, "left": overAPage, "tab": "nope"}},
	} {
		if res := sh.client.PostJSON(queueRoute, body); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
	}
	if got := sh.client.PostJSON(queueRoute, over(10_000)); !strings.Contains(got.Body, "Run this from the list.") {
		t.Errorf("got %s", got.Body)
	}
	// The page's own runs still stop at 10,000.
	sh.client.PostJSON("/admin/api/v1/resources/products/actions/restock/selection", over(overAPage)).AssertStatus(http.StatusUnprocessableEntity)
	if len(sh.listed(t)) != 0 {
		t.Error("something was kept")
	}
}

func TestQueueingAsksTheResource(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)

	sh.client.PostJSON("/admin/api/v1/resources/nothing/actions/restock/queue", over(overAPage)).AssertStatus(http.StatusNotFound)
	sh.client.PostJSON("/admin/api/v1/resources/products/actions/nothing/queue", over(overAPage)).AssertStatus(http.StatusNotFound)
	sh.closed.Store(true)
	sh.client.PostJSON(queueRoute, over(overAPage)).AssertStatus(http.StatusForbidden)
}

func TestAPersonHasAFewRunsAtATime(t *testing.T) {
	t.Parallel()

	sh := restocking(t, overAPage, nil)
	queuetest.New(sh.client)
	for range saved.MostUnfinished {
		sh.kept(t, sh.user.AuthIdentifier(), saved.Run{})
	}

	res := sh.client.PostJSON(queueRoute, over(overAPage)).AssertStatus(http.StatusUnprocessableEntity)

	if !strings.Contains(res.Body, "You have too many background tasks.") || len(sh.listed(t)) != saved.MostUnfinished {
		t.Errorf("got %s", res.Body)
	}
}

func TestStoppingAndRemovingARun(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)
	r := sh.kept(t, sh.user.AuthIdentifier(), saved.Run{Total: 3})
	path := myRuns + "/" + itoa(r.ID)

	sh.client.DeleteJSON(path, nil).AssertStatus(http.StatusConflict)
	sh.client.PostJSON(path+"/stop", nil).AssertStatus(http.StatusNoContent)
	sh.client.PostJSON(path+"/stop", nil).AssertStatus(http.StatusNoContent)
	if got := sh.listed(t); len(got) != 1 || got[0].State != "stopped" {
		t.Fatalf("got %+v", got)
	}
	sh.client.DeleteJSON(path, nil).AssertStatus(http.StatusNoContent)
	if got := sh.listed(t); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAnotherUsersRunDoesNotExist(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)
	theirs := sh.kept(t, "999", saved.Run{Total: 3})
	path := myRuns + "/" + itoa(theirs.ID)

	if got := sh.listed(t); len(got) != 0 {
		t.Errorf("listed %+v", got)
	}
	sh.client.PostJSON(path+"/stop", nil).AssertStatus(http.StatusNotFound)
	sh.client.DeleteJSON(path, nil).AssertStatus(http.StatusNotFound)
	sh.client.PostJSON(myRuns+"/abc/stop", nil).AssertStatus(http.StatusNotFound)
	if got, err := saved.AnyRun(sh.client.Context(), theirs.ID); err != nil || got.State != saved.RunWaiting {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestRunsNeedThisSite(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)
	r := sh.kept(t, sh.user.AuthIdentifier(), saved.Run{Total: 3})
	elsewhere := sh.client.WithHeader("Sec-Fetch-Site", "cross-site")

	elsewhere.PostJSON(queueRoute, over(overAPage)).AssertStatus(http.StatusForbidden)
	elsewhere.PostJSON(myRuns+"/"+itoa(r.ID)+"/stop", nil).AssertStatus(http.StatusForbidden)
	elsewhere.DeleteJSON(myRuns+"/"+itoa(r.ID), nil).AssertStatus(http.StatusForbidden)

	if got, err := saved.AnyRun(sh.client.Context(), r.ID); err != nil || got.State != saved.RunWaiting {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestRefusalsGoWithTheRight(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)
	refused, err := json.Marshal([]saved.Refusal{{Key: "1", Title: "chair", Message: "This one is kept."}})
	if err != nil {
		t.Fatal(err)
	}
	sh.kept(t, sh.user.AuthIdentifier(), saved.Run{State: saved.RunDone, Total: 1, Handled: 1, Refused: 1, Refusals: string(refused)})

	got := sh.listed(t)
	want := []api.BulkFailure{{Key: "1", Title: "chair", Message: "This one is kept."}}
	if len(got) != 1 || !slices.Equal(got[0].Refusals, want) {
		t.Fatalf("got %+v", got)
	}
	sh.closed.Store(true)
	if got := sh.listed(t); len(got) != 1 || len(got[0].Refusals) != 0 || got[0].Refused != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestARunThatDoesntMoveSaysSo(t *testing.T) {
	t.Parallel()

	sh := restocking(t, 1, nil)
	waiting := sh.kept(t, sh.user.AuthIdentifier(), saved.Run{Total: 1})
	running := sh.kept(t, sh.user.AuthIdentifier(), saved.Run{Total: 1})
	if _, err := saved.BeginRun(sh.client.Context(), running.ID); err != nil {
		t.Fatal(err)
	}
	slow := func() map[int64]bool {
		out := map[int64]bool{}
		for _, r := range sh.listed(t) {
			out[r.ID] = r.Slow
		}

		return out
	}

	if got := slow(); got[waiting.ID] || got[running.ID] {
		t.Errorf("at once: %v", got)
	}
	sh.client.Travel(90 * time.Second)
	if got := slow(); !got[waiting.ID] || got[running.ID] {
		t.Errorf("after a minute and a half: %v", got)
	}
	sh.client.Travel(time.Minute)
	if got := slow(); !got[waiting.ID] || !got[running.ID] {
		t.Errorf("after two and a half minutes: %v", got)
	}
}

type tasksResource struct{ resource.Base[testapp.Tag] }

func (tasksResource) Meta() resource.Meta { return resource.Meta{Slug: "tasks"} }

func TestTasksIsAReservedName(t *testing.T) {
	t.Parallel()

	err := start(nil, wheelhouse.New(func(cfg *settings) {
		cfg.Resources = []resource.Resource{tasksResource{}}
	}))

	if err == nil || !strings.Contains(err.Error(), "tasks") {
		t.Errorf("got %v", err)
	}
}
