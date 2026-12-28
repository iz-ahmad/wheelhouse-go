package screens_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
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
	"go.laravel.com/numeric"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	sources "github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// runs serves a screen's actions, as the endpoints will.
type runs struct {
	writes
	ran      *atomic.Int64
	reported func() []error
}

// stocked is Product's resource with actions, and a policy that may withhold
// parts of it.
type stocked struct {
	resource.Base[testapp.Product]
	actions []action.Action
	policy  *policy.For[testapp.User, testapp.Product]
}

func (s stocked) Actions() []action.Action { return s.actions }

type ruled struct{ stocked }

func (r ruled) Policy() policy.Policy { return *r.policy }

func open() *policy.For[testapp.User, testapp.Product] {
	return &policy.For[testapp.User, testapp.Product]{
		ViewAny:    always,
		View:       onProduct,
		AllRecords: true,
	}
}

func serveActions(t *testing.T, resources []resource.Resource, with ...func(*laravel.Options)) runs {
	t.Helper()

	var found problems.List
	options := screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}
	screen := screens.Build(resources, options, &found)[0]
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var reports []error
	signedIn := func(handle web.Handler) web.Handler {
		return func(r *web.Request) *web.Response {
			// Requests sent at once share the test's transaction.
			ctx := db.Concurrent(auth.WithUser(r, &testapp.User{ID: 1}))
			if locale := r.Header.Get("Accept-Language"); locale != "" {
				ctx = lang.WithLocale(ctx, locale)
			}

			return handle(r.WithContext(ctx))
		}
	}
	answered := func(value any, err error) *web.Response {
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(value)
	}
	named := func(r *web.Request) screens.Action {
		a, _ := screen.Action(r.PathValue("action"))

		return a
	}
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Errors = web.Errors{Report: func(_ context.Context, err error) {
			mu.Lock()
			defer mu.Unlock()
			reports = append(reports, err)
		}}
		o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
			route.JSON().Post("/a/{action}/{key}", signedIn(func(r *web.Request) *web.Response {
				return answered(screen.Run(r, named(r), r.PathValue("key")))
			})).Precognitive()
			route.JSON().Post("/a/{action}", signedIn(func(r *web.Request) *web.Response {
				return answered(screen.RunPage(r, named(r)))
			})).Precognitive()
			route.JSON().Get("/w/{key}", signedIn(func(r *web.Request) *web.Response {
				return answered(screen.Record(r, r.PathValue("key")))
			}))
			route.JSON().Get("/p", signedIn(func(r *web.Request) *web.Response {
				actions, err := screen.PageActions(r)
				names := []string{}
				for _, a := range actions {
					names = append(names, a.Name)
				}

				return answered(names, err)
			}))
		}
		for _, change := range with {
			change(o)
		}
		// As in production, where an error's text stays on the server.
	}), laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))

	return runs{
		writes: writes{form{client: client, screen: screen}},
		ran:    &atomic.Int64{},
		reported: func() []error {
			mu.Lock()
			defer mu.Unlock()

			return slices.Clone(reports)
		},
	}
}

func (s runs) run(name, key string, body map[string]any) (int, string) {
	path := "/a/" + name
	if key != "" {
		path += "/" + key
	}
	res := s.client.PostJSON(path, body)

	return res.Status, res.Body
}

func expect(t *testing.T, s runs, name, key string, body map[string]any, status int, contains string) {
	t.Helper()

	got, answer := s.run(name, key, body)
	if got != status || !strings.Contains(answer, contains) {
		t.Errorf("%s %s: got %d %s, want %d %q", name, key, got, answer, status, contains)
	}
}

// counting is an action that counts its runs and may do more.
func counting(ran *atomic.Int64, name string, do func(context.Context, *testapp.Product, action.Input) (action.Result, error)) action.EachAction[testapp.Product] {
	return action.Each(name, func(ctx context.Context, p *testapp.Product, in action.Input) (action.Result, error) {
		ran.Add(1)
		if do == nil {
			return action.Result{}, nil
		}

		return do(ctx, p, in)
	}).Can(onProduct)
}

func TestAnActionRunsInsideItsTransaction(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	rename := func(fail bool) action.Action {
		name := "rename"
		if fail {
			name = "fail"
		}

		return counting(ran, name, func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
			if err := model.Update(ctx, p, db.Values{"name": "renamed"}); err != nil {
				return action.Result{}, err
			}
			if fail {
				return action.Result{}, errors.New("something broke")
			}

			return action.Result{}, nil
		})
	}
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{rename(true), rename(false)}}})
	key := stored(t, s.form, kept("first"))

	expect(t, s, "fail", key, nil, http.StatusInternalServerError, "")
	if got := found[testapp.Product](t, s.writes, key).Name; got != "first" {
		t.Errorf("the failed run left %q", got)
	}
	expect(t, s, "rename", key, nil, http.StatusOK, `"Message":"Rename: done."`)
	if got := found[testapp.Product](t, s.writes, key).Name; got != "renamed" {
		t.Errorf("got %q", got)
	}
}

func TestAnActionOutsideTheScopeIsNotFound(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	scoped := open()
	scoped.AllRecords = false
	scoped.Scope = func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return q.WhereEq("active", true)
	}
	s := serveActions(t, []resource.Resource{ruled{stocked{actions: []action.Action{counting(ran, "poke", nil)}, policy: scoped}}})
	hidden := kept("hidden")
	hidden.Active = false
	key := stored(t, s.form, hidden)

	expect(t, s, "poke", key, nil, http.StatusNotFound, "")
	expect(t, s, "poke", "9999", nil, http.StatusNotFound, "")
	if ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestAnActionNeedsViewAndCan(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	no := func() auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return auth.Deny("Not you.") }
	}
	refusedRecord := func(*testapp.Product) auth.Ability[testapp.User] { return no() }
	unseen := open()
	unseen.View = refusedRecord

	s := serveActions(t, []resource.Resource{ruled{stocked{
		actions: []action.Action{counting(ran, "denied", nil).Can(refusedRecord), counting(ran, "allowed", nil)},
		policy:  open(),
	}}})
	key := stored(t, s.form, kept("p"))
	expect(t, s, "denied", key, nil, http.StatusForbidden, "Not you.")

	blind := serveActions(t, []resource.Resource{ruled{stocked{actions: []action.Action{counting(ran, "allowed", nil)}, policy: unseen}}})
	blindKey := stored(t, blind.form, kept("p"))
	expect(t, blind, "allowed", blindKey, nil, http.StatusForbidden, "Not you.")
	if ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestAnAbilityThatFailsIsAnErrorNotAccess(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	broken := func(*testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return errors.New("the roles table is gone") }
	}
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{counting(ran, "poke", nil).Can(broken)}}})
	key := stored(t, s.form, kept("p"))

	status, body := s.run("poke", key, nil)
	if status != http.StatusInternalServerError || strings.Contains(body, "roles") || ran.Load() != 0 {
		t.Errorf("got %d %s, ran %d", status, body, ran.Load())
	}
}

func isLive(p *testapp.Product) bool { return p.Status == testapp.Live }

func TestAnActionThatNoLongerApplies(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{counting(ran, "poke", nil).When(isLive)}}})
	draft := kept("p")
	draft.Status = testapp.Draft
	key := stored(t, s.form, draft)

	expect(t, s, "poke", key, nil, http.StatusUnprocessableEntity, "This no longer applies to the record.")
	if ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestTwoRunsAtOnceDoItOnce(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	once := counting(ran, "sell-out", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		return action.Result{}, model.Update(ctx, p, db.Values{"status": testapp.OutOfStock, "stock": p.Stock + 1})
	}).When(isLive)
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{once}}})
	key := stored(t, s.form, kept("p"))

	statuses := make([]int, 8)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i], _ = s.run("sell-out", key, nil) })
	}
	wg.Wait()

	slices.Sort(statuses)
	if want := []int{200, 422, 422, 422, 422, 422, 422, 422}; !slices.Equal(statuses, want) {
		t.Errorf("got %v", statuses)
	}
	if got := found[testapp.Product](t, s.writes, key).Stock; got != 1 || ran.Load() != 1 {
		t.Errorf("stock %d after %d runs", got, ran.Load())
	}
}

// locks notes which of the records it read were locked.
type locks struct {
	sources.Source
	mu     sync.Mutex
	locked map[any]bool
}

func (l *locks) Find(ctx context.Context, scope sources.Scope, key string, lock bool) (any, error) {
	record, err := l.Source.Find(ctx, scope, key, lock)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.locked[record] = lock

	return record, err
}

// Tests share one transaction, so two runs never wait for each other's lock.
func TestAnActionRunsOnALockedRecord(t *testing.T) {
	t.Parallel()

	spy := &locks{locked: map[any]bool{}}
	var locked atomic.Bool
	look := counting(&atomic.Int64{}, "look", func(_ context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		spy.mu.Lock()
		defer spy.mu.Unlock()
		locked.Store(spy.locked[p])

		return action.Result{}, nil
	})
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{look}}})
	spy.Source, s.screen.Source = s.screen.Source, spy
	key := stored(t, s.form, kept("p"))

	expect(t, s, "look", key, nil, http.StatusOK, "")
	if !locked.Load() {
		t.Error("the record it ran on wasn't locked")
	}
}

func TestSomeoneRefusedLearnsNothingFromTheForm(t *testing.T) {
	t.Parallel()

	refused := func(*testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return auth.Deny("Not you.") }
	}
	ran := &atomic.Int64{}
	ask := counting(ran, "ask", nil).Can(refused).Form(field.Text("note").Required())
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{ask}}})
	key := stored(t, s.form, kept("p"))

	status, body := s.run("ask", key, map[string]any{})
	if status != http.StatusForbidden || strings.Contains(body, "note") {
		t.Errorf("got %d %s", status, body)
	}
}

type purged struct {
	resource.Base[testapp.Category]
}

func (purged) Actions() []action.Action {
	return []action.Action{action.Each("purge", func(ctx context.Context, c *testapp.Category, _ action.Input) (action.Result, error) {
		return action.Result{}, model.Delete(ctx, c)
	}).Can(func(*testapp.Category) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return nil }
	})}
}

func TestAnActionThatDeletesARecordInUseSaysSo(t *testing.T) {
	t.Parallel()

	s := serveActions(t, []resource.Resource{purged{}})
	used := &testapp.Category{Name: "Lamps"}
	categories(t, s.writes, used)
	stored(t, s.form, &testapp.Part{CategoryID: used.ID, Name: "p", Qty: 1})

	expect(t, s, "purge", strconvKey(used.ID), nil, http.StatusUnprocessableEntity,
		"This would break a link between records, so the database refused it.")
}

func TestARefusalIsSaidInThePersonsLanguage(t *testing.T) {
	t.Parallel()

	held := func(name string) action.Action {
		return counting(&atomic.Int64{}, name, func(context.Context, *testapp.Product, action.Input) (action.Result, error) {
			return action.Result{}, fmt.Errorf("publishing: %w", action.Refuse("It is held back."))
		})
	}
	page := action.Page("all", func(context.Context, action.Input) (action.Result, error) {
		return action.Result{}, action.Refuse("It is held back.")
	}).Can(anyone)
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{held("one"), page}}},
		func(o *laravel.Options) {
			o.Translations = fstest.MapFS{"es.json": {Data: []byte(`{"It is held back.":"Está retenido."}`)}}
		})
	key := stored(t, s.form, kept("p"))

	s.client = s.client.WithHeader("Accept-Language", "es")
	for _, run := range [][2]string{{"one", key}, {"all", ""}} {
		expect(t, s, run[0], run[1], nil, http.StatusUnprocessableEntity, `"Está retenido."`)
	}
}

type given struct {
	note           string
	count          int64
	weight         numeric.Decimal
	loud           bool
	on             date.Date
	at             time.Time
	colour         string
	hidden         string
	hiddenWasGiven bool
}

func TestInvalidInputRunsNothing(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	var got given
	var mu sync.Mutex
	ask := counting(ran, "ask", func(_ context.Context, _ *testapp.Product, in action.Input) (action.Result, error) {
		mu.Lock()
		defer mu.Unlock()
		var err error
		read := func(e error) {
			err = errors.Join(err, e)
		}
		var e error
		got.note, e = in.Get[string]("note")
		read(e)
		got.count, e = in.Get[int64]("count")
		read(e)
		got.weight, e = in.Get[numeric.Decimal]("weight")
		read(e)
		got.loud, e = in.Get[bool]("loud")
		read(e)
		got.on, e = in.Get[date.Date]("on")
		read(e)
		got.at, e = in.Get[time.Time]("at")
		read(e)
		got.colour, e = in.Get[string]("colour")
		read(e)
		got.hidden, e = in.Get[string]("reason")
		read(e)
		got.hiddenWasGiven = in.Has("reason")

		return action.Result{}, err
	}).Form(
		field.Text("note").Required().Max(5), field.Number("count").Min(1), field.Decimal("weight"),
		field.Toggle("loud"), field.Date("on"), field.DateTime("at"),
		field.Select("colour").Options("red", "blue"),
		field.Text("reason").VisibleWhen(cond.Eq("colour", "blue")),
	)
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{ask}}})
	key := stored(t, s.form, kept("p"))

	expect(t, s, "ask", key, map[string]any{}, http.StatusUnprocessableEntity, `"note"`)
	expect(t, s, "ask", key, map[string]any{"note": "too long"}, http.StatusUnprocessableEntity, `"note"`)
	expect(t, s, "ask", key, map[string]any{"note": "ok", "count": "0"}, http.StatusUnprocessableEntity, `"count"`)
	expect(t, s, "ask", key, map[string]any{"note": "ok", "colour": "green"}, http.StatusUnprocessableEntity, `"colour"`)
	if ran.Load() != 0 {
		t.Fatalf("ran %d times", ran.Load())
	}

	// A field nobody asked for, and one that is hidden, are not given.
	expect(t, s, "ask", key, map[string]any{
		"note": "ok", "count": "3", "weight": "1.25", "loud": true, "on": "2026-05-01",
		"at": "2026-05-01T10:00:00+02:00", "colour": "red", "reason": "ignored", "extra": "x",
	}, http.StatusOK, "")
	want := given{
		note: "ok", count: 3, weight: numeric.MustParse("1.25"), loud: true, on: date.Of(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)),
		at: time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC), colour: "red",
	}
	if !got.weight.Equal(want.weight) {
		t.Errorf("weight %s", got.weight)
	}
	got.weight, want.weight = numeric.Decimal{}, numeric.Decimal{}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	expect(t, s, "ask", key, map[string]any{"note": "ok"}, http.StatusOK, "")
	if got.count != 0 || got.loud || got.colour != "" || got.hiddenWasGiven {
		t.Errorf("empty inputs: got %+v", got)
	}
}

func TestALiveCheckRunsNothing(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	page := action.Page("sync", func(context.Context, action.Input) (action.Result, error) {
		ran.Add(1)

		return action.Result{}, nil
	})
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{
		counting(ran, "bare", nil), counting(ran, "asked", nil).Form(field.Text("note")), page,
	}}})
	key := stored(t, s.form, kept("p"))
	live := s
	live.client = s.client.WithPrecognition()

	for _, what := range []struct{ name, key string }{{"bare", key}, {"asked", key}, {"sync", ""}} {
		expect(t, live, what.name, what.key, map[string]any{"note": "x"}, http.StatusNoContent, "")
	}
	if ran.Load() != 0 {
		t.Errorf("a live check ran it %d times", ran.Load())
	}
	expect(t, live, "asked", key, map[string]any{"note": 5}, http.StatusUnprocessableEntity, "")
}

func TestAPickedRecordMustBeVisible(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	var picked atomic.Int64
	move := counting(ran, "move", func(_ context.Context, _ *testapp.Product, in action.Input) (action.Result, error) {
		id, err := in.Get[int64]("category")
		picked.Store(id)

		return action.Result{}, err
	}).Form(field.BelongsTo("category").Required())
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{move}}, secretCategories{}})
	shown, secret := &testapp.Category{Name: "Lamps"}, &testapp.Category{Name: "secret"}
	categories(t, s.writes, shown, secret)
	key := stored(t, s.form, kept("p"))

	expect(t, s, "move", key, map[string]any{"category": secret.ID}, http.StatusUnprocessableEntity, `"category"`)
	expect(t, s, "move", key, map[string]any{}, http.StatusUnprocessableEntity, `"category"`)
	expect(t, s, "move", key, map[string]any{"category": shown.ID}, http.StatusOK, "")
	if ran.Load() != 1 || picked.Load() != shown.ID {
		t.Errorf("ran %d with %d", ran.Load(), picked.Load())
	}
}

// secretCategories hides the category called "secret".
type secretCategories struct {
	resource.Base[testapp.Category]
}

func (secretCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{
		ViewAny: always,
		View:    func(*testapp.Category) auth.Ability[testapp.User] { return always() },
		Scope: func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.Where("name", "!=", "secret")
		},
	}
}

func TestADatabaseRefusalIsInOurWords(t *testing.T) {
	t.Parallel()

	drain := action.Each("drain", func(ctx context.Context, p *testapp.Part, _ action.Input) (action.Result, error) {
		return action.Result{}, model.Update(ctx, p, db.Values{"qty": -1})
	})
	s := serveActions(t, []resource.Resource{drainable{actions: []action.Action{drain}}, resource.Of[testapp.Category]()})
	category := &testapp.Category{Name: "c"}
	categories(t, s.writes, category)
	part := &testapp.Part{Name: "p", CategoryID: category.ID, Qty: 1}
	if err := model.Create(s.client.Context(), part); err != nil {
		t.Fatal(err)
	}

	res := s.client.PostJSON("/a/drain/"+strconvKey(part.ID), nil)
	refusedWith(t, "drain", res, http.StatusUnprocessableEntity, "The database can't store one of these values.")
}

type drainable struct {
	resource.Base[testapp.Part]
	actions []action.Action
}

func (d drainable) Actions() []action.Action { return d.actions }

func TestAnUnexpectedErrorIsReportedAndNotShown(t *testing.T) {
	t.Parallel()

	broken := counting(&atomic.Int64{}, "broken", func(context.Context, *testapp.Product, action.Input) (action.Result, error) {
		return action.Result{}, errors.New("the payment key sk_live_123 was refused")
	})
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{broken}}})
	key := stored(t, s.form, kept("p"))

	status, body := s.run("broken", key, nil)
	if status != http.StatusInternalServerError || strings.Contains(body, "sk_live") {
		t.Errorf("got %d %s", status, body)
	}
	if got := s.reported(); len(got) != 1 || !strings.Contains(got[0].Error(), "sk_live") {
		t.Errorf("reported %v", got)
	}
}

func TestARefusalFromTheActionIsShown(t *testing.T) {
	t.Parallel()

	ship := counting(&atomic.Int64{}, "ship", func(context.Context, *testapp.Product, action.Input) (action.Result, error) {
		return action.Result{}, action.Refuse("It has already shipped.")
	})
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{ship}}})
	key := stored(t, s.form, kept("p"))

	expect(t, s, "ship", key, nil, http.StatusUnprocessableEntity, `"message":"It has already shipped."`)
}

func TestResultsOnlyLeadToThisSite(t *testing.T) {
	t.Parallel()

	var to atomic.Value
	send := counting(&atomic.Int64{}, "send", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		if err := model.Update(ctx, p, db.Values{"name": "sent"}); err != nil {
			return action.Result{}, err
		}

		return action.Result{Message: "Sent.", To: to.Load().(string)}, nil
	})
	s := serveActions(t, []resource.Resource{stocked{actions: []action.Action{send}}, resource.Of[testapp.Category]()})

	for _, refused := range []string{
		"//evil.test", `/\evil.test`, "https://evil.test", "javascript:alert(1)", "products/../x", "products/..", "products/a/b",
		"/invoices\n", "nowhere/1", "products/", "evil.test",
	} {
		key := stored(t, s.form, kept("kept"))
		to.Store(refused)
		status, body := s.run("send", key, nil)
		if status != http.StatusInternalServerError {
			t.Errorf("%q: got %d %s", refused, status, body)
		}
		if got := found[testapp.Product](t, s.writes, key).Name; got != "kept" {
			t.Errorf("%q: the run was kept", refused)
		}
	}
	for _, allowed := range []string{"", "products", "products/12", "products/new", "categories/3", "/invoices/3", "/", "/a?b=c"} {
		key := stored(t, s.form, kept("kept"))
		to.Store(allowed)
		expect(t, s, "send", key, nil, http.StatusOK, `"Message":"Sent."`)
	}
}

func TestOnlyActionsThatApplyAndAreAllowedAreOffered(t *testing.T) {
	t.Parallel()

	ran := &atomic.Int64{}
	never := func(*testapp.Product) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return auth.Deny("No.") }
	}
	page := func(name string, allowed bool) action.Action {
		return action.Page(name, onNone).Can(func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return auth.Allow(allowed) }
		})
	}
	draft := kept("p")
	draft.Status = testapp.Draft
	s := serveActions(t, []resource.Resource{ruled{stocked{actions: []action.Action{
		counting(ran, "yes", nil), counting(ran, "only-live", nil).When(isLive), counting(ran, "not-me", nil).Can(never),
		page("sync", true), page("purge", false),
	}, policy: open()}}})
	key := stored(t, s.form, draft)

	if got := s.record(t, key).Actions; !slices.Equal(got, []string{"yes"}) {
		t.Errorf("got %v", got)
	}
	if got := decode[[]string](t, s.client.GetJSON("/p")); !slices.Equal(got, []string{"sync"}) {
		t.Errorf("page: got %v", got)
	}
	expect(t, s, "sync", "", nil, http.StatusOK, `"Message":"Sync: done."`)
	expect(t, s, "purge", "", nil, http.StatusForbidden, "")
}

func TestAfterCommitRunsOnceWhenADeadlockRepeatsTheAction(t *testing.T) {
	t.Parallel()

	var attempts, mailed atomic.Int64
	mail := action.Each("mail", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		if err := db.AfterCommit(ctx, func(context.Context) error { mailed.Add(1); return nil }); err != nil {
			return action.Result{}, err
		}
		if attempts.Add(1) == 1 {
			return action.Result{}, &db.QueryError{Err: errors.New("deadlock"), Failure: db.Deadlock}
		}

		return action.Result{}, nil
	})
	var found problems.List
	screen := screens.Build([]resource.Resource{stocked{actions: []action.Action{mail}}},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)[0]
	// Without RefreshDatabase's transaction, as a real request runs.
	client := laraveltest.New(t, testapp.Options(nil),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "actions.db")}),
		laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
			o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
				route.JSON().Post("/mail/{key}", func(r *web.Request) *web.Response {
					a, _ := screen.Action("mail")
					out, err := screen.Run(r.WithContext(auth.WithUser(r, &testapp.User{ID: 1})), a, r.PathValue("key"))
					if err != nil {
						return web.Fail(err)
					}

					return web.JSON(out)
				})
			}
		}))
	client.Command("migrate").AssertSuccessful()
	product := kept("p")
	if err := model.Create(client.Context(), product); err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/mail/"+strconvKey(product.ID), nil).AssertOK()
	if attempts.Load() != 2 || mailed.Load() != 1 {
		t.Errorf("%d attempts, %d mails", attempts.Load(), mailed.Load())
	}
}
