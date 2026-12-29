package screens_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// readForm is what a function read of its form.
type readForm struct {
	Note, Body, Mail string
	Count, Category  int64
	Amount           numeric.Decimal
	Flag             bool
	Day              date.Date
	At               time.Time
	Status           testapp.Status
	Filled           []string
}

// mood is written with a mark it doesn't take off again.
type mood string

func (m mood) MarshalText() ([]byte, error) { return []byte("~" + string(m)), nil }

type queueable struct {
	resource.Base[testapp.Product]
	seen *[]readForm
}

func (queueable) Filters() []filter.Filter { return []filter.Filter{filter.BelongsTo("category")} }

func (q queueable) Actions() []action.Action {
	names := []string{"note", "body", "mail", "count", "amount", "flag", "day", "at", "category", "status"}
	all := []layout.Node{
		field.Text("note"), field.Textarea("body"), field.Email("mail"), field.Number("count"), field.Decimal("amount"),
		field.Toggle("flag"), field.Date("day"), field.DateTime("at"), field.BelongsTo("category"),
		field.Select("status").Options(testapp.Draft, testapp.Live),
	}
	read := func(_ context.Context, _ *testapp.Product, in action.Input) (action.Result, error) {
		var out readForm
		var errs [10]error
		out.Note, errs[0] = in.Get[string]("note")
		out.Body, errs[1] = in.Get[string]("body")
		out.Mail, errs[2] = in.Get[string]("mail")
		out.Count, errs[3] = in.Get[int64]("count")
		out.Amount, errs[4] = in.Get[numeric.Decimal]("amount")
		out.Flag, errs[5] = in.Get[bool]("flag")
		out.Day, errs[6] = in.Get[date.Date]("day")
		out.At, errs[7] = in.Get[time.Time]("at")
		out.Category, errs[8] = in.Get[int64]("category")
		out.Status, errs[9] = in.Get[testapp.Status]("status")
		for _, err := range errs {
			if err != nil {
				return action.Result{}, err
			}
		}
		for _, name := range names {
			if in.Has(name) {
				out.Filled = append(out.Filled, name)
			}
		}
		*q.seen = append(*q.seen, out)

		return action.Result{}, nil
	}

	return []action.Action{
		action.Each("fill", read).Form(all...),
		action.Each("moody", onOne).Form(field.Select("mood").Options(mood("calm"), mood("cross"))),
		action.Each("plain", onOne),
		action.Each("alone", onOne).Single(),
		action.Each("here", onOne).NoQueue(),
		action.Page("sweep", onNone),
	}
}

// asking answers /ask/{action}, /one/{action}/{key} and /bulk/{action}.
type asking struct {
	writes
	screen   *screens.Screen
	matching screens.Matching
	asked    screens.Asked
	input    []byte
	keys     []string
	mu       sync.Mutex
	reports  []string
}

func serveAsking(t *testing.T, seen *[]readForm, resources ...resource.Resource) *asking {
	t.Helper()

	if len(resources) == 0 {
		resources = []resource.Resource{queueable{seen: seen}, filteredCategories{}}
	}
	var found problems.List
	screen := screens.Build(resources, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)[0]
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	a := &asking{screen: screen}
	signedIn := func(handle web.Handler) web.Handler {
		return func(r *web.Request) *web.Response {
			return handle(r.WithContext(auth.WithUser(r, &testapp.User{ID: 1})))
		}
	}
	answer := func(value any, err error) *web.Response {
		var recounted *screens.Recounted
		switch {
		case err != nil && strings.Contains(err.Error(), "records match now"):
			recounted = err.(*screens.Recounted)

			return web.JSON(recounted).WithStatus(recounted.StatusCode())
		case err != nil:
			return web.Fail(err)
		}

		return web.JSON(value)
	}
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Errors = web.Errors{Report: func(_ context.Context, err error) {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.reports = append(a.reports, err.Error())
		}}
		o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
			route.JSON().Post("/ask/{action}", signedIn(func(r *web.Request) *web.Response {
				asked, input, err := screen.Ask(r, r.PathValue("action"), a.matching)
				a.asked, a.input = asked, input

				return answer("asked", err)
			}))
			route.JSON().Post("/one/{action}/{key}", signedIn(func(r *web.Request) *web.Response {
				title, err := screen.One(r, r.PathValue("action"), a.input, r.PathValue("key"), nil)

				return answer(title, err)
			}))
			route.JSON().Post("/bulk/{action}", signedIn(func(r *web.Request) *web.Response {
				chosen, _ := screen.Action(r.PathValue("action"))
				report, err := screen.RunBulk(r, chosen, screens.Selection{Keys: a.keys})

				return answer(report, err)
			}))
		}
	}))
	a.writes = writes{form{client: client, screen: screen}}

	return a
}

type filteredCategories struct {
	resource.Base[testapp.Category]
}

type tickets struct{ resource.Base[testapp.Ticket] }

func (a *asking) products(t *testing.T, names ...string) []string {
	t.Helper()

	var keys []string
	for _, name := range names {
		p := testapp.Product{Name: name, Status: testapp.Draft, Price: testapp.Money{Amount: 1, Currency: "EUR"}}
		if err := model.Create(a.client.Context(), &p); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, strconv.FormatInt(p.ID, 10))
	}

	return keys
}

func (a *asking) ask(t *testing.T, name string, body map[string]any) *webtest.Response {
	t.Helper()

	return a.client.PostJSON("/ask/"+name, body)
}

func (a *asking) asksOK(t *testing.T, name string, body map[string]any) {
	t.Helper()

	if res := a.ask(t, name, body); res.Status != http.StatusOK {
		t.Fatalf("asking %s: %d %s", name, res.Status, res.Body)
	}
}

func TestInputsComeBackAsTheirTypes(t *testing.T) {
	t.Parallel()

	var seen []readForm
	a := serveAsking(t, &seen)
	category := testapp.Category{Name: "Tools"}
	if err := model.Create(a.client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	a.keys = a.products(t, "chair")
	a.matching = screens.Matching{Count: 1}

	filled := map[string]any{
		"note": "a note", "body": "two\nlines", "mail": "ana@example.com", "count": "9007199254740993",
		"amount": "12.50", "flag": true, "day": "2026-12-30", "at": "2026-12-30T09:30:00+06:00",
		"category": strconv.FormatInt(category.ID, 10), "status": string(testapp.Live),
	}
	for name, body := range map[string]map[string]any{"filled": filled, "empty": {}} {
		seen = nil
		if res := a.client.PostJSON("/bulk/fill", body); res.Status != http.StatusOK {
			t.Fatalf("%s: running in the page: %d %s", name, res.Status, res.Body)
		}
		a.asksOK(t, "fill", body)
		if res := a.client.PostJSON("/one/fill/"+a.keys[0], nil); res.Status != http.StatusOK {
			t.Fatalf("%s: running one: %d %s", name, res.Status, res.Body)
		}
		if len(seen) != 2 {
			t.Fatalf("%s: the function ran %d times", name, len(seen))
		}
		if !reflect.DeepEqual(seen[0], seen[1]) {
			t.Errorf("%s: in the page it read\n%+v\nand in the background\n%+v", name, seen[0], seen[1])
		}
		if name == "filled" && (len(seen[1].Filled) != 10 || seen[1].Count != 9007199254740993 || seen[1].At.Hour() != 3) {
			t.Errorf("%s: got %+v", name, seen[1])
		}
		if name == "empty" && len(seen[1].Filled) != 0 {
			t.Errorf("%s: got %+v", name, seen[1])
		}
	}
}

func TestAnInputThatChangesInJSONIsRefused(t *testing.T) {
	t.Parallel()

	a := serveAsking(t, new([]readForm))
	a.products(t, "chair")
	a.matching = screens.Matching{Count: 1}

	res := a.ask(t, "moody", map[string]any{"mood": "calm"})
	if res.Status != http.StatusInternalServerError {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	if len(a.reports) != 1 || !strings.Contains(a.reports[0], `"mood"`) || !strings.Contains(a.reports[0], "NoQueue") {
		t.Errorf("reported %q", a.reports)
	}
}

func TestAnInputTooLongToKeepIsRefused(t *testing.T) {
	t.Parallel()

	a := serveAsking(t, new([]readForm))
	a.products(t, "chair")
	a.matching = screens.Matching{Count: 1}

	res := a.ask(t, "fill", map[string]any{"body": strings.Repeat("é", 31_000)})
	if res.Status != http.StatusUnprocessableEntity || !strings.Contains(res.Body, "too long to run in the background") {
		t.Errorf("got %d %.200s", res.Status, res.Body)
	}
}

func TestAskCountsAgain(t *testing.T) {
	t.Parallel()

	a := serveAsking(t, new([]readForm))
	keys := a.products(t, "chair", "desk", "lamp")

	a.matching = screens.Matching{Count: 2}
	if res := a.ask(t, "plain", nil); res.Status != http.StatusConflict || !strings.Contains(res.Body, "3") {
		t.Errorf("a changed number: %d %s", res.Status, res.Body)
	}
	a.matching.Count = 3
	a.asksOK(t, "plain", nil)
	if a.asked.Until != keys[2] || string(a.input) != "{}" || !slices.Equal(a.asked.Narrowed, []string{"tab:"}) || len(a.asked.Shape) != 64 {
		t.Errorf("got %+v and %s", a.asked, a.input)
	}

	for name, matching := range map[string]screens.Matching{
		"none":                 {Count: 0},
		"over the most":        {Count: screens.MostQueued + 1},
		"an unknown tab":       {Request: screens.Request{Tab: "nope"}, Count: 3},
		"an unreadable filter": {Request: screens.Request{Filters: []string{"category:x"}}, Count: 3},
		"the trash":            {Request: screens.Request{Tab: screens.TrashTab}, Count: 3},
	} {
		a.matching = matching
		if res := a.ask(t, "plain", nil); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	a.matching = screens.Matching{Count: screens.MostQueued + 1}
	if res := a.ask(t, "plain", nil); !strings.Contains(res.Body, "at most 100,000") {
		t.Errorf("over the most: %s", res.Body)
	}

	a.matching = screens.Matching{Count: 3}
	for _, name := range []string{"alone", "here", "sweep", "nothing", "restore", "force-delete"} {
		if res := a.ask(t, name, nil); res.Status != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	for name, want := range map[string]bool{"plain": true, "fill": true, "delete": true, "alone": false, "here": false, "sweep": false, "restore": false} {
		if got := a.screen.Queueable(name); got != want {
			t.Errorf("Queueable(%q) is %v", name, got)
		}
	}
}

func TestABatchStopsAtTheLastKeyAskedFor(t *testing.T) {
	t.Parallel()

	a := serveAsking(t, new([]readForm))
	keys := a.products(t, "chair", "desk", "lamp")
	a.matching = screens.Matching{Count: 3}
	a.asksOK(t, "plain", nil)
	a.products(t, "stool")

	ctx := auth.WithUser(a.client.Context(), &testapp.User{ID: 1})
	for _, tt := range []struct {
		after string
		limit int
		want  []string
	}{
		{"", 2, keys[:2]},
		{keys[1], 2, keys[2:]},
		{keys[2], 2, []string{}},
	} {
		got, err := a.screen.Batch(ctx, a.asked, tt.after, tt.limit)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("after %q: got %q, %v", tt.after, got, err)
		}
	}
	if err := a.screen.Still(ctx, a.asked); err != nil {
		t.Errorf("the same list: %v", err)
	}
	changed := a.asked
	changed.Shape = strings.Repeat("0", 64)
	if err := a.screen.Still(ctx, changed); err == nil {
		t.Error("another query was taken for the same")
	}
}

// A time-ordered key says which record is newer. A key of another kind doesn't,
// so the time it was made has to.
func TestARecordMadeLaterWithALowerKeyIsLeftOut(t *testing.T) {
	t.Parallel()

	a := serveAsking(t, nil, tickets{})
	ctx := auth.WithUser(a.client.Context(), &testapp.User{ID: 1})
	made := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	add := func(id string, at time.Time) {
		if err := db.Table("tickets").Insert(ctx, db.Values{"id": id, "created_at": at, "updated_at": at}); err != nil {
			t.Fatal(err)
		}
	}
	add("m", made)
	add("z", made.Add(time.Hour))
	a.matching = screens.Matching{Count: 2}
	a.asksOK(t, "delete", nil)
	add("a", made.Add(2*time.Hour))

	got, err := a.screen.Batch(ctx, a.asked, "", 10)
	if err != nil || !slices.Equal(got, []string{"m", "z"}) {
		t.Errorf("got %q, %v", got, err)
	}
}
