package screens_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// writes serves a screen's operations, as the endpoints will.
type writes struct {
	form
}

func serveWrites(t *testing.T, resources []resource.Resource, with ...func(*laravel.Options)) writes {
	t.Helper()

	var found problems.List
	options := screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}
	screen := screens.Build(resources, options, &found)[0]
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}
	signedIn := func(handle web.Handler) web.Handler {
		return func(r *web.Request) *web.Response {
			// Requests sent at once share the test's transaction.
			return handle(r.WithContext(db.Concurrent(auth.WithUser(r, &testapp.User{ID: 1}))))
		}
	}
	answered := func(value any, err error) *web.Response {
		var stale *screens.Stale
		var moved *screens.Moved
		switch {
		case errors.As(err, &moved):
			return web.JSON(moved).WithStatus(moved.StatusCode())
		case errors.As(err, &stale):
			return web.JSON(stale.Current).WithStatus(stale.StatusCode())
		case err != nil:
			return web.Fail(err)
		default:
			return web.JSON(value)
		}
	}
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
			route.JSON().Post("/w", signedIn(func(r *web.Request) *web.Response {
				key, err := screen.Create(r, r.URL.Query().Get("via"))

				return answered(map[string]string{"key": key}, err)
			})).Precognitive()
			route.JSON().Get("/w/{key}", signedIn(func(r *web.Request) *web.Response {
				return answered(screen.Record(r, r.PathValue("key")))
			}))
			route.JSON().Put("/w/{key}", signedIn(func(r *web.Request) *web.Response {
				return answered(screen.Update(r, r.PathValue("key"), ""))
			})).Precognitive()
			route.JSON().Patch("/w/{key}", signedIn(func(r *web.Request) *web.Response {
				edit, err := r.JSON[struct {
					Field  string             `json:"field"`
					Values map[string]*string `json:"values"`
					Was    map[string]*string `json:"was"`
				}]()
				if err != nil {
					return web.Fail(err)
				}

				return answered(screen.Edit(r, r.PathValue("key"), screens.FieldEdit{Field: edit.Field, Values: edit.Values, Was: edit.Was}))
			}))
			route.JSON().Delete("/w/{key}", signedIn(func(r *web.Request) *web.Response {
				return answered("", screen.Delete(r, r.PathValue("key")))
			}))
			route.JSON().Get("/o/{field}", signedIn(func(r *web.Request) *web.Response {
				options, more, err := screen.Options(r, r.PathValue("field"), r.URL.Query().Get("search"))

				return answered(map[string]any{"options": options, "more": more}, err)
			}))
		}
		for _, change := range with {
			change(o)
		}
	}))

	return writes{form{client: client, screen: screen}}
}

func decode[T any](t *testing.T, res *webtest.Response) T {
	t.Helper()

	var out T
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("got %d %s: %v", res.Status, res.Body, err)
	}

	return out
}

func (w writes) record(t *testing.T, key string) screens.Record {
	t.Helper()

	res := w.client.GetJSON("/w/" + key)
	if res.Status != http.StatusOK {
		t.Fatalf("reading %s: got %d %s", key, res.Status, res.Body)
	}

	return decode[screens.Record](t, res)
}

// The inputs of a record as they come back, with changes on top.
func (w writes) edited(t *testing.T, key string, changes map[string]any) map[string]any {
	t.Helper()

	record := w.record(t, key)
	body := map[string]any{"_version": record.Version}
	for name, value := range record.Values {
		body[name] = value.Value
	}
	for name, value := range changes {
		body[name] = value
	}

	return body
}

func refusedWith(t *testing.T, what string, res *webtest.Response, status int, message string) {
	t.Helper()

	if res.Status != status || !strings.Contains(res.Body, message) {
		t.Errorf("%s: got %d %s, want %d %q", what, res.Status, res.Body, status, message)
	}
	for _, leaked := range []string{"SQL", "select ", "insert ", "constraint"} {
		if strings.Contains(res.Body, leaked) {
			t.Errorf("%s: the database's words are shown: %s", what, res.Body)
		}
	}
}

func found[T any](t *testing.T, w writes, key any) T {
	t.Helper()

	record, err := model.Query[T]().Find(w.client.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	return record
}

func counted[T any](t *testing.T, w writes) int {
	t.Helper()

	n, err := model.Query[T]().Count(w.client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return n
}

// Only active products exist, and one operation may be withheld.
type shelfProducts struct {
	products
	deny string
}

func (s shelfProducts) Policy() policy.Policy {
	ability := func(operation string) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return auth.Allow(s.deny != operation) }
	}
	onRecord := func(operation string) func(*testapp.Product) auth.Ability[testapp.User] {
		return func(*testapp.Product) auth.Ability[testapp.User] { return ability(operation) }
	}

	return policy.For[testapp.User, testapp.Product]{
		ViewAny: func() auth.Ability[testapp.User] { return ability("viewAny") },
		View:    onRecord("view"),
		Create:  func() auth.Ability[testapp.User] { return ability("create") },
		Update:  onRecord("update"),
		Delete:  onRecord("delete"),
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.WhereEq("active", true)
		},
	}
}

func shelf1(deny string) shelfProducts {
	return shelfProducts{products: inForm(
		field.Text("name"), field.Select("status"), field.Money("price").Currency("EUR"),
		field.Number("stock"), field.Toggle("active"),
	), deny: deny}
}

func newProduct(name string, active bool) map[string]any {
	return map[string]any{"name": name, "status": "live", "price": "1", "price_currency": "EUR", "stock": "1", "active": active}
}

func kept(name string) *testapp.Product {
	return &testapp.Product{Name: name, Status: testapp.Live, Price: testapp.Money{Amount: 100, Currency: "EUR"}, Active: true}
}

func TestOnlyFormFieldsAreWritten(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{inForm(
		field.Text("name"), field.Select("status"), field.Money("price").Currency("EUR"), field.Number("stock"),
		field.Toggle("active"), field.Textarea("description").ReadOnly(), field.Date("released_on").OnlyOnCreate(),
	)})
	description, token := "kept", "kept"
	product := kept("p")
	product.Description, product.APIToken, product.CostNote = &description, &token, "kept"
	key := stored(t, w.form, product)
	before := found[testapp.Product](t, w, product.ID)

	forced := map[string]any{
		"id": 999, "created_at": "2000-01-01T00:00:00Z", "api_token": "taken", "cost_note": "taken",
		"description": "changed", "released_on": "2026-01-01", "price_amount": 1,
	}
	res := w.client.PutJSON("/w/"+key, w.edited(t, key, forced))
	if res.Status != http.StatusOK {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	if after := found[testapp.Product](t, w, product.ID); !reflect.DeepEqual(after, before) {
		t.Errorf("got %+v, want %+v", after, before)
	}

	body := newProduct("new", true)
	body["id"], body["api_token"], body["cost_note"], body["description"] = 999, "taken", "taken", "changed"
	body["released_on"] = "2026-01-01"
	res = w.client.PostJSON("/w", body)
	created := found[testapp.Product](t, w, decode[map[string]string](t, res)["key"])
	if created.ID == 999 || created.APIToken != nil || created.CostNote != "" || created.Description != nil || created.ReleasedOn == nil {
		t.Errorf("created: got %+v", created)
	}
}

func TestARecordIsGivenWithItsVersionAndWhatMayBeDone(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{shelf1("delete")})
	key := stored(t, w.form, kept("p"))

	got := w.record(t, key)

	if got.Key != key || got.Title != "p" || len(got.Version) != 64 || !got.MayUpdate || got.MayDelete {
		t.Errorf("got %+v", got)
	}
	if price := got.Values["price"].Value; price == nil || *price != "1.00" {
		t.Errorf("price: got %v", price)
	}
}

func TestARecordOutsideTheScopeIs404Everywhere(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{shelf1("")})
	hidden := kept("hidden")
	hidden.Active = false
	key := stored(t, w.form, hidden)

	for what, res := range map[string]*webtest.Response{
		"record":     w.client.GetJSON("/w/" + key),
		"update":     w.client.PutJSON("/w/"+key, newProduct("x", true)),
		"delete":     w.client.DeleteJSON("/w/" + key),
		"not a key":  w.client.GetJSON("/w/abc"),
		"no options": w.client.GetJSON("/o/name"),
	} {
		if res.Status != http.StatusNotFound {
			t.Errorf("%s: got %d %s", what, res.Status, res.Body)
		}
	}
	if after := found[testapp.Product](t, w, hidden.ID); after.Name != "hidden" {
		t.Errorf("got %+v", after)
	}
}

func TestEachOperationAsksItsOwnAbility(t *testing.T) {
	t.Parallel()

	for _, denied := range []string{"view", "create", "update", "delete"} {
		w := serveWrites(t, []resource.Resource{shelf1(denied)})
		key := stored(t, w.form, kept("p"))
		body := newProduct("p", true)
		if denied != "view" {
			body = w.edited(t, key, nil)
		}
		got := map[string]int{
			"view":   w.client.GetJSON("/w/" + key).Status,
			"create": w.client.PostJSON("/w", newProduct("n", true)).Status,
			"update": w.client.PutJSON("/w/"+key, body).Status,
			"delete": w.client.DeleteJSON("/w/" + key).Status,
		}
		for operation, status := range got {
			want := http.StatusOK
			// A record that may not be opened may not be edited either.
			if operation == denied || denied == "view" && operation == "update" {
				want = http.StatusForbidden
			}
			if status != want {
				t.Errorf("without %s: %s got %d, want %d", denied, operation, status, want)
			}
		}
	}
}

func TestARecordCantLeaveTheScope(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var events []string
	note := func(what string) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, what)
	}
	w := serveWrites(t, []resource.Resource{shelf1("")}, func(o *laravel.Options) {
		o.Listeners = append(o.Listeners,
			laravel.Listen(func(context.Context, model.Created[testapp.Product]) error { note("created"); return nil }),
			laravel.Listen(func(context.Context, model.Updated[testapp.Product]) error { note("updated"); return nil }),
		)
	})
	product := kept("p")
	key := stored(t, w.form, product)
	mu.Lock()
	events = nil
	mu.Unlock()

	const message = "You can't save this: the record would leave what you may see."
	refusedWith(t, "create", w.client.PostJSON("/w", newProduct("n", false)), http.StatusForbidden, message)
	refusedWith(t, "update", w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"active": false})), http.StatusForbidden, message)

	if after := found[testapp.Product](t, w, product.ID); !after.Active || counted[testapp.Product](t, w) != 1 || len(events) != 0 {
		t.Errorf("got %+v, %d records, events %v", after, counted[testapp.Product](t, w), events)
	}
}

func TestAStaleWriteIsRefused(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{shelf1("")})
	product := kept("p")
	key := stored(t, w.form, product)
	opened := w.edited(t, key, map[string]any{"name": "mine"})

	if err := model.Update(w.client.Context(), product, db.Values{"name": "theirs"}); err != nil {
		t.Fatal(err)
	}
	res := w.client.PutJSON("/w/"+key, opened)
	if current := decode[screens.Record](t, res); res.Status != http.StatusConflict || *current.Values["name"].Value != "theirs" {
		t.Errorf("got %d %s", res.Status, res.Body)
	}

	opened = w.edited(t, key, map[string]any{"name": "mine"})
	if err := model.Update(w.client.Context(), product, db.Values{"cost_note": "outside the form"}); err != nil {
		t.Fatal(err)
	}
	if res := w.client.PutJSON("/w/"+key, opened); res.Status != http.StatusOK || decode[screens.Record](t, res).Title != "mine" {
		t.Errorf("a column outside the form: got %d %s", res.Status, res.Body)
	}

	for what, version := range map[string]any{"missing": nil, "short": "abc", "not text": 5} {
		body := w.edited(t, key, map[string]any{"name": "other"})
		body["_version"] = version
		refusedWith(t, what, w.client.PutJSON("/w/"+key, body), http.StatusUnprocessableEntity, "Reload the page and try again.")
	}
}

func TestOfEightWritersOneWins(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{shelf1("")})
	key := stored(t, w.form, kept("p"))
	var bodies []map[string]any
	for i := range 8 {
		bodies = append(bodies, w.edited(t, key, map[string]any{"name": fmt.Sprintf("writer %d", i)}))
	}

	statuses := make([]int, len(bodies))
	var wg sync.WaitGroup
	for i, body := range bodies {
		wg.Go(func() { statuses[i] = w.client.PutJSON("/w/"+key, body).Status })
	}
	wg.Wait()

	slices.Sort(statuses)
	want := []int{200, 409, 409, 409, 409, 409, 409, 409}
	if !slices.Equal(statuses, want) {
		t.Errorf("got %v", statuses)
	}
}

func TestEveryKindIsStoredOnCreate(t *testing.T) {
	t.Parallel()

	r := everyKind()
	r.form = layout.Stack(r.form, field.Text("alias"))
	w := serveWrites(t, []resource.Resource{r})

	res := w.client.PostJSON("/w", map[string]any{
		"name": "n", "note": "a note", "starts_at": "2026-03-04T05:06:07Z", "ratio": "1.5", "seats": "200",
		"fee": "12", "fee_currency": "EUR", "online": false, "deposit": "0.05", "alias": "also",
	})
	if res.Status != http.StatusOK {
		t.Fatalf("got %d %s", res.Status, res.Body)
	}
	got := found[testapp.Meeting](t, w, decode[map[string]string](t, res)["key"])

	if got.Note == nil || *got.Note != "a note" || got.StartsAt == nil || got.StartsAt.UTC().Hour() != 5 ||
		got.Ratio == nil || *got.Ratio != 1.5 || got.Seats != 200 || got.Fee != (testapp.Fee{Amount: 1200, Currency: "EUR"}) ||
		got.Online == nil || *got.Online || got.Deposit == nil || *got.Deposit != 5 || got.Alias.String != "also" || !got.Alias.Valid {
		t.Errorf("got %+v", got)
	}
}

func TestAZeroIsStoredOverTheDatabasesDefault(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{widgets{}})

	res := w.client.PostJSON("/w", map[string]any{"name": "zeroed", "active": false, "rank": "0"})

	if got := found[testapp.Widget](t, w, decode[map[string]string](t, res)["key"]); got.Active || got.Rank != 0 {
		t.Errorf("got %+v", got)
	}
}

type linked struct{ products }

func linkedProducts() linked {
	return linked{inForm(field.Text("name"), field.BelongsTo("category"), field.Money("price").Currency("EUR"))}
}

func categories(t *testing.T, w writes, records ...*testapp.Category) {
	t.Helper()

	for _, c := range records {
		if err := model.Create(w.client.Context(), c); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnInvisibleLinkIsKeptAndNotNamed(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{linkedProducts(), teamCategories{}})
	mine, theirs, other := testapp.Category{TeamID: 1, Name: "mine"}, testapp.Category{TeamID: 2, Name: "theirs"}, testapp.Category{TeamID: 2, Name: "other"}
	categories(t, w, &mine, &theirs, &other)
	product := kept("p")
	product.CategoryID = &theirs.ID
	key := stored(t, w.form, product)

	got := w.record(t, key).Values["category"]
	if !got.Hidden || got.Label != "" || got.Value == nil || *got.Value != strconvKey(theirs.ID) {
		t.Errorf("got %+v", got)
	}
	res := w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"name": "renamed"}))
	if after := found[testapp.Product](t, w, product.ID); res.Status != http.StatusOK || *after.CategoryID != theirs.ID {
		t.Errorf("keeping it: got %d %s", res.Status, res.Body)
	}
	res = w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"category": strconvKey(other.ID)}))
	refusedWith(t, "choosing another hidden one", res, http.StatusUnprocessableEntity, "The selected category is invalid.")

	res = w.client.PutJSON("/w/"+key, w.edited(t, key, map[string]any{"category": strconvKey(mine.ID)}))
	if got := decode[screens.Record](t, res).Values["category"]; got.Hidden || got.Label != "mine" {
		t.Errorf("a visible one: got %+v", got)
	}
}

func TestOptionsOfferWhatTheUserMaySee(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{linkedProducts(), teamCategories{}})
	for i := 25; i > 0; i-- {
		categories(t, w, &testapp.Category{TeamID: 1, Name: fmt.Sprintf("cat %02d", i)})
	}
	categories(t, w, &testapp.Category{TeamID: 2, Name: "cat 00"})

	type answer struct {
		Options []screens.Option
		More    bool
	}
	all := decode[answer](t, w.client.GetJSON("/o/category"))
	if len(all.Options) != 20 || !all.More || all.Options[0].Label != "cat 01" || all.Options[19].Label != "cat 20" || all.Options[0].Value == "" {
		t.Errorf("got %+v", all)
	}
	some := decode[answer](t, w.client.GetJSON("/o/category?search=T+2"))
	if len(some.Options) != 6 || some.More || some.Options[0].Label != "cat 20" {
		t.Errorf("searched: got %+v", some)
	}
	if res := w.client.GetJSON("/o/name"); res.Status != http.StatusNotFound {
		t.Errorf("a field that picks nothing: got %d", res.Status)
	}
}

type closedCategories struct {
	resource.Base[testapp.Category]
}

func (closedCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{AllRecords: true}
}

func TestOptionsOfAResourceTheUserMayNotSeeAreRefused(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{linkedProducts(), closedCategories{}})

	if res := w.client.GetJSON("/o/category"); res.Status != http.StatusForbidden {
		t.Errorf("got %d %s", res.Status, res.Body)
	}
}

type widgets struct {
	resource.Base[testapp.Widget]
	unique    bool
	meanwhile validation.Rule
}

func (w widgets) Form() layout.Node {
	name := field.Text("name")
	if w.unique {
		name = name.Unique()
	}

	rank := field.Number("rank")
	if w.meanwhile != nil {
		rank = rank.Rules(w.meanwhile)
	}

	return layout.Stack(name, field.Toggle("active"), rank)
}

type parts struct {
	resource.Base[testapp.Part]
	meanwhile validation.Rule
}

func (p parts) Form() layout.Node {
	qty := field.Number("qty")
	if p.meanwhile != nil {
		qty = qty.Rules(p.meanwhile)
	}

	return layout.Stack(field.Text("name"), field.BelongsTo("category"), qty)
}

type usedCategories struct {
	resource.Base[testapp.Category]
}

// meanwhile is a change another request makes between a check and the write:
// as a rule of a later field, it runs once, after the earlier fields passed.
type meanwhile struct {
	once   sync.Once
	change func(context.Context) error
}

func (m *meanwhile) Validate(ctx context.Context, _ validation.Field) (err error) {
	m.once.Do(func() { err = m.change(ctx) })

	return err
}

// Each case has its own transaction, ended before the next: two that write the
// same key would wait for each other.
func TestWhatTheDatabaseRefusesIsSaidInWords(t *testing.T) {
	t.Parallel()

	const refused = http.StatusUnprocessableEntity
	widget := map[string]any{"name": "taken", "active": true, "rank": "1"}

	t.Run("unique without a rule", func(t *testing.T) {
		w := serveWrites(t, []resource.Resource{widgets{}})
		stored(t, w.form, &testapp.Widget{Name: "taken"})

		refusedWith(t, "create", w.client.PostJSON("/w", widget), refused, "Another record already has one of these values.")
	})

	t.Run("unique after its rule passed", func(t *testing.T) {
		taken := &meanwhile{change: func(ctx context.Context) error {
			return model.Create(ctx, &testapp.Widget{Name: "taken"})
		}}
		w := serveWrites(t, []resource.Resource{widgets{unique: true, meanwhile: taken}})

		refusedWith(t, "create", w.client.PostJSON("/w", widget), refused, "The name has already been taken.")
	})

	t.Run("a record that left", func(t *testing.T) {
		gone := testapp.Category{TeamID: 1, Name: "gone"}
		leave := &meanwhile{change: func(ctx context.Context) error {
			_, err := db.Table("categories").WhereEq("id", gone.ID).Delete(ctx)

			return err
		}}
		w := serveWrites(t, []resource.Resource{parts{meanwhile: leave}, resource.Of[testapp.Category]()})
		categories(t, w, &gone)

		res := w.client.PostJSON("/w", map[string]any{"name": "p", "category": strconvKey(gone.ID), "qty": "1"})
		refusedWith(t, "create", res, refused, "Something this record points at no longer exists.")
	})

	t.Run("a check", func(t *testing.T) {
		w := serveWrites(t, []resource.Resource{parts{}, resource.Of[testapp.Category]()})
		category := testapp.Category{TeamID: 1, Name: "c"}
		categories(t, w, &category)

		res := w.client.PostJSON("/w", map[string]any{"name": "p", "category": strconvKey(category.ID), "qty": "-1"})
		refusedWith(t, "create", res, refused, "The database can't store one of these values.")
	})

	t.Run("a record in use", func(t *testing.T) {
		w := serveWrites(t, []resource.Resource{usedCategories{}})
		category := testapp.Category{TeamID: 1, Name: "used"}
		categories(t, w, &category)
		stored(t, w.form, &testapp.Part{CategoryID: category.ID, Name: "p", Qty: 1})

		res := w.client.DeleteJSON("/w/" + strconvKey(category.ID))
		refusedWith(t, "delete", res, refused, "Other records use this one, so it can't be deleted.")
	})
}

func TestALiveCheckWritesAndLocksNothing(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var queries []string
	w := serveWrites(t, []resource.Resource{shelf1("")}, func(o *laravel.Options) {
		o.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
			mu.Lock()
			defer mu.Unlock()
			queries = append(queries, strings.ToLower(q.SQL))
		}
	})
	key := stored(t, w.form, kept("p"))
	body := w.edited(t, key, map[string]any{"name": "checked"})
	mu.Lock()
	queries = nil
	mu.Unlock()

	live := w.client.WithPrecognition()
	for what, res := range map[string]*webtest.Response{
		"update": live.PutJSON("/w/"+key, body),
		"create": live.PostJSON("/w", newProduct("n", true)),
	} {
		if res.Status != http.StatusNoContent {
			t.Errorf("%s: got %d %s", what, res.Status, res.Body)
		}
	}
	res := live.PostJSON("/w", map[string]any{"name": "", "price": "x"})
	refusedWith(t, "a bad value", res, http.StatusUnprocessableEntity, "The status field is required.")

	mu.Lock()
	defer mu.Unlock()
	for _, q := range queries {
		if strings.HasPrefix(q, "insert") || strings.HasPrefix(q, "update") || strings.Contains(q, "for update") {
			t.Errorf("got %q", q)
		}
	}
}

type gadgets struct{ resource.Base[testapp.Gadget] }

func (gadgets) Form() layout.Node { return field.Text("name") }

func TestAHooksErrorIsShown(t *testing.T) {
	t.Parallel()

	w := serveWrites(t, []resource.Resource{gadgets{}})
	locked := stored(t, w.form, &testapp.Gadget{Name: "locked"})
	held := stored(t, w.form, &testapp.Gadget{Name: "keep"})

	res := w.client.PutJSON("/w/"+locked, w.edited(t, locked, map[string]any{"name": "other"}))
	refusedWith(t, "a status of its own", res, 423, "This one is locked.")

	// Outside debug mode the framework keeps a plain error's words to itself.
	res = w.client.DeleteJSON("/w/" + held)
	if res.Status != http.StatusInternalServerError || counted[testapp.Gadget](t, w) != 2 {
		t.Errorf("any other error: got %d %s", res.Status, res.Body)
	}
}
