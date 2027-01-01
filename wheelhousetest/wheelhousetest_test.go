package wheelhousetest_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

// Tags are read by staff and changed by admins. The tag "secret" is nobody's.
type Tags struct{ resource.Base[testapp.Tag] }

func (Tags) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{
		ViewAny: staff,
		View:    func(*testapp.Tag) auth.Ability[testapp.User] { return staff() },
		Create:  admins,
		Update:  func(*testapp.Tag) auth.Ability[testapp.User] { return admins() },
		Delete:  func(*testapp.Tag) auth.Ability[testapp.User] { return admins() },
		Scope: func(_ context.Context, q *model.Builder[testapp.Tag]) *model.Builder[testapp.Tag] {
			return q.Where("name", "!=", "secret")
		},
	}
}

type Categories struct {
	resource.Base[testapp.Category]
}

func (Categories) Table() []column.Column { return []column.Column{column.Text("name")} }

func (Categories) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.Number("team_id").Required())
}

func (Categories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{ViewAny: admins, AllRecords: true}
}

type Products struct{ resource.Base[testapp.Product] }

func (Products) Form() layout.Node {
	return layout.Stack(
		field.Text("name").Required(),
		field.Toggle("active"),
		field.Number("stock").Default(5),
		field.Select("status").Default(testapp.Draft),
		field.Money("price").Required(),
		field.Textarea("description").ReadOnly(),
		field.Date("released_on").OnlyOnCreate(),
	)
}

func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name"), column.Money("price").Sum().Avg(), column.Number("stock").Sum().Max().Count(),
		column.Date("released_on").Min(),
	}
}

func (Products) Detail() layout.Node {
	return layout.Stack(
		column.Text("name"), column.Money("price"), column.Number("stock"), column.Badge("status"),
		column.Boolean("active"), column.Date("released_on"),
	)
}

func (Products) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("status"), filter.NumberRange("stock")}
}

func (Products) Tabs() []tab.Tab {
	return []tab.Tab{tab.All(), tab.Where("stocked", func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return q.Where("stock", ">", 0)
	})}
}

func (Products) Actions() []action.Action {
	return []action.Action{
		action.Each("publish", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
			switch p.Name {
			case "held":
				return action.Result{}, action.Refuse("It is held back.")
			case "broken":
				return action.Result{}, errors.New("the mail server is gone")
			}

			return action.Result{}, model.Update(ctx, p, db.Values{"status": testapp.Live})
		}).When(func(p *testapp.Product) bool { return p.Status == testapp.Draft }),
		action.Each("restock", func(ctx context.Context, p *testapp.Product, in action.Input) (action.Result, error) {
			quantity, err := in.Get[int64]("quantity")
			if err != nil {
				return action.Result{}, err
			}

			return action.Result{}, model.Update(ctx, p, db.Values{"stock": p.Stock + quantity})
		}).Single().Form(field.Number("quantity").Required().Min(1)).
			Can(func(*testapp.Product) auth.Ability[testapp.User] { return admins() }),
		action.Page("recount", func(context.Context, action.Input) (action.Result, error) {
			return action.Result{}, nil
		}).Can(admins),
	}
}

func staff() auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return nil }
}

func admins() auth.Ability[testapp.User] {
	return func(_ context.Context, user *testapp.User) error { return auth.Allow(user.IsAdmin) }
}

type app struct {
	client        *laraveltest.Client
	admin, member *testapp.User
}

func start(t *testing.T, path string) app {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(_ context.Context, user *testapp.User) error { return auth.Allow(user.Name != "Outsider") }
		cfg.Resources = []resource.Resource{Tags{}, Categories{}, Products{}}
		cfg.AllowAll = true
	}), laraveltest.Env(map[string]string{"WHEELHOUSE_PATH": path, "DATABASE_URL": testapp.DatabaseURL()}))
	a := app{client: client}
	for name, user := range map[string]**testapp.User{"Admin": &a.admin, "Member": &a.member} {
		made := testapp.User{Name: name, Email: strings.ToLower(name) + "@example.com", IsAdmin: name == "Admin"}
		if err := model.Create(client.Context(), &made); err != nil {
			t.Fatal(err)
		}
		*user = &made
	}

	return a
}

func (a app) tag(t *testing.T, name string) int64 {
	t.Helper()

	tag := testapp.Tag{Name: name}
	if err := model.Create(a.client.Context(), &tag); err != nil {
		t.Fatal(err)
	}

	return tag.ID
}

// recorder takes the kit's failures, to see that an assertion fails and what it
// says.
type recorder struct {
	testing.TB
	said []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.said = append(r.said, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	runtime.Goexit()
}

// fails runs check against a panel that records, and returns what it said.
func fails(t *testing.T, a app, user *testapp.User, check func(*wheelhousetest.Panel), says ...string) {
	t.Helper()

	r := &recorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var panel *wheelhousetest.Panel
		if user == nil {
			panel = wheelhousetest.AsGuest(r, a.client)
		} else {
			panel = wheelhousetest.As(r, a.client, user)
		}
		check(panel)
	}()
	<-done

	if len(r.said) == 0 {
		t.Error("it passed")
	}
	for _, want := range says {
		if !strings.Contains(strings.Join(r.said, "\n"), want) {
			t.Errorf("no %q in %q", want, r.said)
		}
	}
}

func who(user *testapp.User) string { return "user " + user.AuthIdentifier() }

func TestOpeningThePanel(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	outsider := testapp.User{Name: "Outsider", Email: "o@example.com"}
	if err := model.Create(a.client.Context(), &outsider); err != nil {
		t.Fatal(err)
	}

	wheelhousetest.As(t, a.client, a.admin).AssertOpen().AssertMenu("tags", "categories", "products")
	wheelhousetest.As(t, a.client, a.member).AssertOpen().AssertMenu("tags", "products")
	wheelhousetest.As(t, a.client, &outsider).AssertClosed()
	wheelhousetest.AsGuest(t, a.client).AssertClosed()

	fails(t, a, a.admin, func(p *wheelhousetest.Panel) { p.AssertClosed() }, who(a.admin))
	fails(t, a, &outsider, func(p *wheelhousetest.Panel) { p.AssertOpen() }, who(&outsider), "403")
	fails(t, a, nil, func(p *wheelhousetest.Panel) { p.AssertOpen() }, "a guest")
	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.AssertMenu("tags", "categories", "products") }, who(a.member), "[tags products]")
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) { p.AssertMenu("categories", "tags") }, "[tags categories products]")
}

func TestAClosedResource(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")

	wheelhousetest.As(t, a.client, a.member).Resource("categories").AssertClosed()
	wheelhousetest.AsGuest(t, a.client).Resource("tags").AssertClosed()

	fails(t, a, a.admin, func(p *wheelhousetest.Panel) { p.Resource("categories").AssertClosed() }, who(a.admin), "categories")
	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.Resource("catgories").AssertClosed() }, "catgories", "404")
	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.Resource("categories").Keys() }, who(a.member), "categories", "403")
}

func TestWhatAUserSees(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	shown, secret := a.tag(t, "shown"), a.tag(t, "secret")
	tags := wheelhousetest.As(t, a.client, a.member).Resource("tags")

	tags.AssertSees(shown).AssertSees(strconv.FormatInt(shown, 10)).AssertDoesNotSee(secret)
	if got := tags.Keys(); !slices.Equal(got, []string{strconv.FormatInt(shown, 10)}) {
		t.Errorf("got %v", got)
	}
	tags.Record(shown).AssertOK()
	tags.Record(secret).AssertNotFound()

	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.Resource("tags").AssertSees(secret) },
		who(a.member), "tags", strconv.FormatInt(secret, 10))
	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.Resource("tags").AssertDoesNotSee(shown) },
		who(a.member), "tags", strconv.FormatInt(shown, 10))
	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.Resource("tags").AssertSees(testapp.Tag{ID: shown}) }, "testapp.Tag", "key")
}

func TestARecordOnTheSecondPageIsFound(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	var ids []int64
	for i := range 130 {
		ids = append(ids, a.tag(t, fmt.Sprintf("tag %03d", i)))
	}
	tags := wheelhousetest.As(t, a.client, a.admin).Resource("tags")

	if got := tags.Keys(); len(got) != 130 {
		t.Errorf("%d keys", len(got))
	}
	// The newest come first, so the first made is on the last page.
	tags.AssertSees(ids[0], ids[119])
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) { p.Resource("tags").AssertDoesNotSee(ids[10]) })
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		wheelhousetest.SetLimit(p, 100)
		p.Resource("tags").Keys()
	}, "more than 100 records")
}

func TestWriting(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	id := a.tag(t, "old")
	admin, member := wheelhousetest.As(t, a.client, a.admin), wheelhousetest.As(t, a.client, a.member)

	admin.Resource("tags").Create(wheelhousetest.Values{"name": "new"}).AssertCreated()
	admin.Resource("tags").Create(wheelhousetest.Values{}).AssertInvalid("name")
	admin.Resource("tags").Update(id, wheelhousetest.Values{"name": "changed"}).AssertOK()
	admin.Resource("tags").Update(id, wheelhousetest.Values{"name": nil}).AssertInvalid("name")
	member.Resource("tags").Create(wheelhousetest.Values{"name": "no"}).AssertForbidden()
	member.Resource("tags").Update(id, wheelhousetest.Values{"name": "no"}).AssertForbidden()
	member.Resource("tags").Delete(id).AssertForbidden()
	a.client.AssertDatabaseHas("tags", map[string]any{"name": "changed"}).AssertDatabaseHas("tags", map[string]any{"name": "new"})

	admin.Resource("tags").Delete(id).AssertNoContent()
	a.client.AssertDatabaseMissing("tags", map[string]any{"id": id})
}

func TestUpdatingKeepsOtherFields(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	a.client = a.client.ActingAs(a.admin)
	category := testapp.Category{TeamID: 7, Name: "Tools"}
	if err := model.Create(a.client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	categories := wheelhousetest.As(t, a.client, a.admin).Resource("categories")

	// The policy lets nobody view a category, so there is nothing to send back.
	categories.Update(category.ID, wheelhousetest.Values{"name": "Garden"}).AssertForbidden()

	tagged := a.tag(t, "kept")
	tags := wheelhousetest.As(t, a.client, a.admin).Resource("tags")
	// The form sends the record's version, so a save isn't refused as stale.
	tags.Update(tagged, wheelhousetest.Values{}).AssertOK()
	a.client.AssertDatabaseHas("tags", map[string]any{"id": tagged, "name": "kept"})
}

// As in the browser, a toggle starts off and a field at its default.
func TestANewRecordStartsAsTheFormDoes(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	products := wheelhousetest.As(t, a.client, a.admin).Resource("products")

	price := wheelhousetest.Values{"name": "Lamp", "price": "10", "price_currency": "USD"}
	products.Create(price).AssertCreated()
	a.client.AssertDatabaseHas("products", map[string]any{"name": "Lamp", "active": false, "stock": 5})

	// What the test names wins, and nil empties a field.
	price["active"], price["stock"] = true, nil
	products.Create(price).AssertInvalid("stock")
}

func TestTheKitLeavesTheClientAlone(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")

	wheelhousetest.As(t, a.client, a.admin).AssertOpen()
	a.client.GetJSON("/admin/api/v1/meta").AssertUnauthorized()

	wheelhousetest.AsGuest(t, a.client.ActingAs(a.admin)).AssertClosed()
}

func TestThePanelsPathDoesntMatter(t *testing.T) {
	t.Parallel()

	a := start(t, "/backoffice/panel")
	id := a.tag(t, "one")
	admin := wheelhousetest.As(t, a.client, a.admin).AssertOpen().AssertMenu("tags", "categories", "products")

	admin.Resource("tags").AssertSees(id).Update(id, wheelhousetest.Values{"name": "two"}).AssertOK()
}

type label string

type code int

func (c code) String() string { return "code-" + strconv.Itoa(int(c)) }

func TestAValueTheKitCantSend(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	wheelhousetest.As(t, a.client, a.admin).Resource("tags").Create(wheelhousetest.Values{"name": label("typed")}).AssertCreated()
	wheelhousetest.As(t, a.client, a.admin).Resource("tags").Create(wheelhousetest.Values{"name": code(7)}).AssertCreated()
	a.client.AssertDatabaseHas("tags", map[string]any{"name": "typed"}).AssertDatabaseHas("tags", map[string]any{"name": "7"})

	for value, says := range map[any]string{struct{}{}: "struct {}", 1.5: "float64", time.Unix(0, 0): `"2006-01-02T15:04:05Z"`} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
			p.Resource("tags").Create(wheelhousetest.Values{"name": value})
		}, `"name"`, says)
	}
}

type title struct{}

func (title) String() string { return "title" }

func TestAKeyIsWrittenAsThePanelWritesIt(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	listed := a.tag(t, "listed")
	wheelhousetest.As(t, a.client, a.admin).Resource("tags").AssertSees(code(listed), &listed)

	for _, key := range []any{code(listed), &listed} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
			p.Resource("tags").AssertDoesNotSee(key)
		}, "lists record")
	}
}

func TestOnlyASavedRecordsKeyIsAccepted(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")

	for _, key := range []any{0, "", nil, (*int64)(nil), testapp.Tag{}, &testapp.Tag{}, title{}} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
			p.Resource("tags").AssertDoesNotSee(key)
		}, "the key of a saved record")
	}
}

func TestAPointerIsSentAsWhatItPointsTo(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	tags := wheelhousetest.As(t, a.client, a.admin).Resource("tags")
	name := "pointed"
	tags.Create(wheelhousetest.Values{"name": &name}).AssertCreated()
	a.client.AssertDatabaseHas("tags", map[string]any{"name": "pointed"})
	tags.Create(wheelhousetest.Values{"name": (*time.Time)(nil)}).AssertStatus(http.StatusUnprocessableEntity)
	tags.Create(wheelhousetest.Values{"name": sql.NullString{String: "stored", Valid: true}}).AssertCreated()
	tags.Create(wheelhousetest.Values{"name": sql.NullString{}}).AssertStatus(http.StatusUnprocessableEntity)

	moment := time.Unix(0, 0)
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("tags").Create(wheelhousetest.Values{"name": &moment})
	}, "time.Time")
}

func TestAMisspelledValueFailsTheTest(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")

	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("tags").Create(wheelhousetest.Values{"namme": "typo"})
	}, `no input "namme" on tags, did you mean "name"?`)
	a.client.AssertDatabaseCount("tags", 0)

	id := a.tag(t, "kept")
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("tags").Update(id, wheelhousetest.Values{"colour": "red"})
	}, `no input "colour" on tags`, "name")
}

func TestAReadOnlyValueFailsTheTest(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	products := func(p *wheelhousetest.Panel) *wheelhousetest.Resource { return p.Resource("products") }

	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		products(p).Create(wheelhousetest.Values{"name": "Lamp", "price": "1", "price_currency": "EUR", "description": "x"})
	}, `"description"`, "read-only")
	a.client.AssertDatabaseCount("products", 0)

	made := wheelhousetest.As(t, a.client, a.admin).Resource("products").
		Create(wheelhousetest.Values{"name": "Lamp", "price": "1", "price_currency": "EUR", "released_on": "2026-05-01"}).
		AssertCreated()
	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal([]byte(made.Body), &created); err != nil {
		t.Fatal(err)
	}
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		products(p).Update(created.Key, wheelhousetest.Values{"released_on": "2026-06-01"})
	}, `"released_on"`, "created")
	wheelhousetest.As(t, a.client, a.admin).Resource("products").
		Update(created.Key, wheelhousetest.Values{"name": "Desk lamp"}).AssertOK()
}

func TestAClosedResourceMustExist(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")

	fails(t, a, a.member, func(p *wheelhousetest.Panel) { p.Resource("prducts").AssertClosed() },
		`no resource prducts, did you mean "products"?`, "404")
	fails(t, a, nil, func(p *wheelhousetest.Panel) { p.Resource("prducts").AssertClosed() },
		`no resource prducts, did you mean "products"?`, "401")
}

func TestAFilteredListAndATab(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	var made []int64
	for name, p := range map[string]*testapp.Product{
		"draft, none": {Status: testapp.Draft}, "live, some": {Status: testapp.Live, Stock: 7},
	} {
		p.Name, p.Price = name, testapp.Money{Amount: 1, Currency: "EUR"}
		if err := model.Create(a.client.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
	var none, some testapp.Product
	for _, found := range []struct {
		into *testapp.Product
		name string
	}{{&none, "draft, none"}, {&some, "live, some"}} {
		got, err := model.Query[testapp.Product]().WhereEq("name", found.name).First(a.client.Context())
		if err != nil {
			t.Fatal(err)
		}
		*found.into, made = got, append(made, got.ID)
	}
	products := wheelhousetest.As(t, a.client, a.admin).Resource("products")

	products.Filter("status", "live").AssertSees(some.ID).AssertDoesNotSee(none.ID)
	products.Tab("stocked").AssertSees(some.ID).AssertDoesNotSee(none.ID)
	products.Tab("stocked").Filter("status", "draft", "live").Filter("stock", "..10").AssertSees(some.ID)
	// A copy is narrowed, never the resource it came from.
	products.AssertSees(made[0], made[1])

	stocked := products.Where(`{"all":[["stock","between","1.."]]}`)
	stocked.AssertSees(some.ID).AssertDoesNotSee(none.ID)
	products.AssertSees(none.ID)

	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").Filter("nope", "1").Keys()
	}, "left out the filter nope:1")
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").Filter("status", "live", "gone").AssertSees(some.ID)
	}, "left out the filter status:gone")
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").Where(`{"all":[["nope","is","x"]]}`).Keys()
	}, "can't be listed: status 422")
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").Tab("nope").Keys()
	}, `has no tab "nope"`)
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").Filter("status", "live").AssertSees(none.ID)
	}, "doesn't list record")
}

func (a app) product(t *testing.T, name string, status testapp.Status) int64 {
	t.Helper()

	product := testapp.Product{Name: name, Status: status, Price: testapp.Money{Amount: 1, Currency: "EUR"}}
	if err := model.Create(a.client.Context(), &product); err != nil {
		t.Fatal(err)
	}

	return product.ID
}

func (a app) read(t *testing.T, id int64) testapp.Product {
	t.Helper()

	product, err := model.Query[testapp.Product]().Find(a.client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return product
}

func TestRunningAnAction(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	id := a.product(t, "Lamp", testapp.Draft)
	admin := wheelhousetest.As(t, a.client, a.admin).Resource("products")
	member := wheelhousetest.As(t, a.client, a.member).Resource("products")

	admin.AssertActions(id, "publish", "restock")
	member.AssertActions(id, "publish")
	admin.Act("restock", id, wheelhousetest.Values{"quantity": 3}).AssertOK()
	admin.Act("restock", id, wheelhousetest.Values{"quantity": 0}).AssertInvalid("quantity")
	member.Act("restock", id, wheelhousetest.Values{"quantity": 3}).AssertForbidden()
	admin.Act("publish", id, nil).AssertOK()
	admin.Act("publish", id, nil).AssertUnprocessable()
	admin.Start("recount", nil).AssertOK()
	member.Start("recount", nil).AssertForbidden()
	if got := a.read(t, id); got.Stock != 3 || got.Status != testapp.Live {
		t.Errorf("got %+v", got)
	}

	for says, check := range map[string]func(*wheelhousetest.Resource){
		`did you mean "publish"`:  func(r *wheelhousetest.Resource) { r.Act("publsh", id, nil) },
		`did you mean "recount"`:  func(r *wheelhousetest.Resource) { r.Start("recont", nil) },
		"no action":               func(r *wheelhousetest.Resource) { r.Start("publish", nil) },
		`did you mean "quantity"`: func(r *wheelhousetest.Resource) { r.Act("restock", id, wheelhousetest.Values{"quantty": 1}) },
		"takes no inputs":         func(r *wheelhousetest.Resource) { r.Act("publish", id, wheelhousetest.Values{"quantity": 1}) },
		"offers":                  func(r *wheelhousetest.Resource) { r.AssertActions(id, "publish") },
		`did you mean "restock"`:  func(r *wheelhousetest.Resource) { r.AssertActions(id, "restok") },
	} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) { check(p.Resource("products")) }, says)
	}
}

func TestRunningOnMany(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	var drafts []any
	for range 130 {
		drafts = append(drafts, a.product(t, "d", testapp.Draft))
	}
	live, held := a.product(t, "l", testapp.Live), a.product(t, "held", testapp.Draft)
	products := wheelhousetest.As(t, a.client, a.admin).Resource("products")

	products.ActOn("publish", append(drafts, live, held, 999999), nil).
		AssertDone(130).AssertSkipped(2).AssertRefused(held)

	again := a.product(t, "d2", testapp.Draft)
	a.product(t, "d3", testapp.Draft)
	products.Filter("status", "draft").Where(`{"all":[["name","starts","d"]]}`).ActOnAll("publish", nil).AssertDone(2).AssertSkipped(0)
	products.Filter("status", "draft").ActOnAll("publish", nil).AssertDone(0).AssertRefused(held)
	if a.read(t, again).Status != testapp.Live {
		t.Error("it wasn't published")
	}
	products.Filter("status", "out_of_stock").ActOnAll("publish", nil).AssertDone(0)
	products.ActOn("delete", []any{live}, nil).AssertDone(1)
	products.AssertDoesNotSee(live)

	a.product(t, "broken", testapp.Draft)
	for says, check := range map[string]func(*wheelhousetest.Resource){
		"done on 5":      func(r *wheelhousetest.Resource) { r.ActOn("publish", []any{held}, nil).AssertDone(5) },
		"skipped 0":      func(r *wheelhousetest.Resource) { r.ActOn("publish", []any{held}, nil).AssertSkipped(3) },
		"wasn't refused": func(r *wheelhousetest.Resource) { r.ActOn("publish", []any{held}, nil).AssertRefused(again) },
		"status 422": func(r *wheelhousetest.Resource) {
			r.ActOn("restock", []any{held}, wheelhousetest.Values{"quantity": 1})
		},
		"stopped":          func(r *wheelhousetest.Resource) { r.Filter("status", "draft").ActOnAll("publish", nil) },
		"no records were":  func(r *wheelhousetest.Resource) { r.ActOn("publish", nil, nil) },
		`has no tab "no"`:  func(r *wheelhousetest.Resource) { r.Tab("no").ActOnAll("publish", nil) },
		"left out the fil": func(r *wheelhousetest.Resource) { r.Filter("nope", "1").ActOnAll("publish", nil) },
	} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) { check(p.Resource("products")) }, says)
	}
}

type uncountedTags struct{ Tags }

func (uncountedTags) Meta() resource.Meta { return resource.Meta{Total: resource.NoTotal} }

func TestActingOnAllOfAnUncountedList(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{uncountedTags{}}
		cfg.AllowAll = true
	}), laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}))
	admin := testapp.User{Name: "Admin", Email: "admin@example.com", IsAdmin: true}
	if err := model.Create(client.Context(), &admin); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two", "three"} {
		if err := model.Create(client.Context(), &testapp.Tag{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	wheelhousetest.As(t, client, &admin).Resource("tags").ActOnAll("delete", nil).AssertDone(3)

	client.AssertDatabaseCount("tags", 0)
}

type pagedTags struct{ Tags }

func (pagedTags) Meta() resource.Meta { return resource.Meta{Paging: resource.CursorPaging} }

// More than a page holds, so that reading them all follows the cursors.
func TestSeeingAllOfAListPagedByCursor(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{pagedTags{}}
		cfg.AllowAll = true
	}), laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}))
	admin := testapp.User{Name: "Admin", Email: "admin@example.com", IsAdmin: true}
	if err := model.Create(client.Context(), &admin); err != nil {
		t.Fatal(err)
	}
	var ids []any
	for i := range 205 {
		tag := testapp.Tag{Name: strconv.Itoa(i)}
		if err := model.Create(client.Context(), &tag); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tag.ID)
	}

	tags := wheelhousetest.As(t, client, &admin).Resource("tags")
	if got := len(tags.Keys()); got != len(ids) {
		t.Errorf("read %d of %d", got, len(ids))
	}
	tags.AssertSees(ids...)
}

func TestEditingOneValue(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	id := a.product(t, "Saw", testapp.Draft)
	panel := wheelhousetest.As(t, a.client, a.admin)
	products := panel.Resource("products")

	products.Edit(id, "stock", wheelhousetest.Values{"stock": 3}).AssertOK()
	// The currency it isn't given stays.
	products.Edit(id, "price", wheelhousetest.Values{"price": "2.50"}).AssertOK()
	products.Edit(id, "name", wheelhousetest.Values{"name": ""}).AssertStatus(http.StatusUnprocessableEntity)
	a.client.AssertDatabaseHas("products", db.Values{"id": id, "name": "Saw", "stock": 3, "price_amount": 250, "price_currency": "EUR"})

	tag := a.tag(t, "kept")
	wheelhousetest.As(t, a.client, a.member).Resource("tags").
		Edit(tag, "name", wheelhousetest.Values{"name": "changed"}).AssertForbidden()
	a.client.AssertDatabaseHas("tags", db.Values{"name": "kept"})

	for says, check := range map[string]func(*wheelhousetest.Resource){
		`no field "stok" on products, did you mean "stock"?`: func(r *wheelhousetest.Resource) {
			r.Edit(id, "stok", wheelhousetest.Values{"stok": 1})
		},
		`no input "colour" on the field "price" of products`: func(r *wheelhousetest.Resource) {
			r.Edit(id, "price", wheelhousetest.Values{"colour": "red"})
		},
		`"description" on products is read-only`: func(r *wheelhousetest.Resource) {
			r.Edit(id, "description", wheelhousetest.Values{"description": "x"})
		},
		`"released_on" on products is set only when a record is created`: func(r *wheelhousetest.Resource) {
			r.Edit(id, "released_on", wheelhousetest.Values{"released_on": "2026-01-02"})
		},
	} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) { check(p.Resource("products")) }, says)
	}
}

func TestAssertingTotals(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	panel := wheelhousetest.As(t, a.client, a.admin)
	products := panel.Resource("products")
	products.AssertTotal("price", "sum", "").AssertTotal("stock", "sum", "").AssertTotal("stock", "count", "0")

	for name, p := range map[string]testapp.Product{
		"saw":  {Stock: 2, Status: testapp.Live, Price: testapp.Money{Amount: 995, Currency: "EUR"}},
		"nail": {Stock: 3, Status: testapp.Draft, Price: testapp.Money{Amount: 5, Currency: "EUR"}},
		"tea":  {Status: testapp.Draft, Price: testapp.Money{Amount: 300, Currency: "JPY"}},
	} {
		p.Name = name
		if err := model.Create(a.client.Context(), &p); err != nil {
			t.Fatal(err)
		}
	}

	products.AssertTotal("price", "sum", "10.00 EUR, 300 JPY").AssertTotal("price", "avg", "5.00 EUR, 300 JPY").
		AssertTotal("stock", "sum", "5").AssertTotal("stock", "max", "3").AssertTotal("stock", "count", "3").
		AssertTotal("released_on", "min", "")
	products.Tab("stocked").AssertTotal("price", "sum", "10.00 EUR")
	products.Filter("status", "draft").AssertTotal("stock", "sum", "3")
	products.Where(`{"all":[["stock","between","3.."]]}`).AssertTotal("stock", "sum", "3")

	for says, check := range map[string]func(*wheelhousetest.Resource){
		`the sum of stock on products is "5", not "6"`: func(r *wheelhousetest.Resource) { r.AssertTotal("stock", "sum", "6") },
		`no column "stok" on products, did you mean "stock"?`: func(r *wheelhousetest.Resource) {
			r.AssertTotal("stok", "sum", "5")
		},
		`the column "stock" of products has no avg`: func(r *wheelhousetest.Resource) { r.AssertTotal("stock", "avg", "1") },
		`has no tab "no"`:  func(r *wheelhousetest.Resource) { r.Tab("no").AssertTotal("stock", "sum", "5") },
		"left out the fil": func(r *wheelhousetest.Resource) { r.Filter("nope", "1").AssertTotal("stock", "sum", "5") },
	} {
		fails(t, a, a.admin, func(p *wheelhousetest.Panel) { check(p.Resource("products")) }, says)
	}
	fails(t, a, a.member, func(p *wheelhousetest.Panel) {
		p.Resource("categories").AssertTotal("name", "sum", "")
	}, "can't be listed: status 403")
}

func TestAssertingWhatARecordShows(t *testing.T) {
	t.Parallel()

	a := start(t, "/admin")
	saw := testapp.Product{Name: "Saw", Status: testapp.OutOfStock, Stock: 2, Price: testapp.Money{Amount: 995, Currency: "EUR"}}
	if err := model.Create(a.client.Context(), &saw); err != nil {
		t.Fatal(err)
	}

	wheelhousetest.As(t, a.client, a.admin).Resource("products").
		AssertShows(saw.ID, "name", "Saw").AssertShows(saw.ID, "price", "9.95 EUR").AssertShows(saw.ID, "stock", "2").
		AssertShows(saw.ID, "status", "Out of stock").AssertShows(saw.ID, "active", "false").AssertShows(saw.ID, "released_on", "")

	for says, check := range map[string]func(*wheelhousetest.Panel){
		fmt.Sprintf(`the stock of products/%d shows "2", not "3"`, saw.ID): func(p *wheelhousetest.Panel) {
			p.Resource("products").AssertShows(saw.ID, "stock", "3")
		},
		`no column "stok" on the page of products, did you mean "stock"?`: func(p *wheelhousetest.Panel) {
			p.Resource("products").AssertShows(saw.ID, "stok", "2")
		},
		"tags has no page to read a record on": func(p *wheelhousetest.Panel) {
			p.Resource("tags").AssertShows(1, "name", "x")
		},
		"products/999 can't be read: status 404": func(p *wheelhousetest.Panel) {
			p.Resource("products").AssertShows(999, "name", "x")
		},
	} {
		fails(t, a, a.admin, check, says)
	}
}

// More than the page runs.
const overAPage = 10_001

// owned are products where those noted as theirs are another user's.
type owned struct{ Products }

func (owned) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: staff,
		View:    func(*testapp.Product) auth.Ability[testapp.User] { return staff() },
		Update:  func(*testapp.Product) auth.Ability[testapp.User] { return staff() },
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.Where("cost_note", "!=", "theirs")
		},
	}
}

func (owned) Actions() []action.Action {
	may := func(*testapp.Product) auth.Ability[testapp.User] { return staff() }

	return []action.Action{
		action.Each("publish", func(ctx context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
			switch p.Name {
			case "held":
				return action.Result{}, action.Refuse("It is held back.")
			case "broken":
				return action.Result{}, errors.New("the mail server is gone")
			}

			return action.Result{}, model.Update(ctx, p, db.Values{"status": testapp.Live})
		}).When(func(p *testapp.Product) bool { return p.Status == testapp.Draft }).Can(may),
		action.Each("keep", func(context.Context, *testapp.Product, action.Input) (action.Result, error) {
			return action.Result{}, nil
		}).NoQueue().Can(may),
	}
}

func many(t *testing.T, with ...laraveltest.Option) app {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{owned{}}
		cfg.AllowAll = true
	}), append(with, laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}))...)
	a := app{client: client, admin: &testapp.User{Name: "Admin", Email: "admin@example.com", IsAdmin: true}}
	ctx := client.Context()
	if err := model.Create(ctx, a.admin); err != nil {
		t.Fatal(err)
	}
	for from := 0; from < overAPage; from += 500 {
		rows := make([]db.Values, 0, 500)
		for range min(500, overAPage-from) {
			rows = append(rows, db.Values{
				"name": "p", "status": testapp.Draft, "price_amount": 1, "price_currency": "EUR",
				"stock": 1, "active": true, "cost_note": "", "created_at": date.Now(ctx), "updated_at": date.Now(ctx),
			})
		}
		if err := db.Table("products").Insert(ctx, rows...); err != nil {
			t.Fatal(err)
		}
	}

	return a
}

// noted adds a draft with a note, which says whose it is.
func (a app) noted(t *testing.T, name, note string) int64 {
	t.Helper()

	id := a.product(t, name, testapp.Draft)
	if _, err := db.Table("products").WhereEq("id", id).Update(a.client.Context(), db.Values{"cost_note": note}); err != nil {
		t.Fatal(err)
	}

	return id
}

func TestActOnAllGoesThroughTheQueue(t *testing.T) {
	t.Parallel()

	a := many(t, laraveltest.Queue("database"))
	queuetest.New(a.client)
	held, theirs := a.product(t, "held", testapp.Draft), a.noted(t, "p", "theirs")

	wheelhousetest.As(t, a.client, a.admin).Resource("products").ActOnAll("publish", nil).
		AssertDone(overAPage).AssertSkipped(0).AssertRefused(held)

	if a.read(t, theirs).Status != testapp.Draft {
		t.Error("another user's record was published")
	}
	// As a run in the page leaves nothing behind.
	a.client.AssertDatabaseCount("wheelhouse_runs", 0)

	var last int64
	for range 50 {
		last = a.product(t, "held", testapp.Draft)
	}
	// A queued run lists the first 50 refusals, so the test says as much.
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").ActOnAll("publish", nil).AssertRefused(last)
	}, "first 50")

	a.product(t, "broken", testapp.Draft)
	fails(t, a, a.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").ActOnAll("publish", nil)
	}, "1 failed on an unexpected error")
}

func TestActOnAllSaysWhyItCantTakeSoMany(t *testing.T) {
	t.Parallel()

	without := many(t)
	fails(t, without, without.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").ActOnAll("publish", nil)
	}, "more than 10000", `laraveltest.Queue("database")`)

	with := many(t, laraveltest.Queue("database"))
	fails(t, with, with.admin, func(p *wheelhousetest.Panel) {
		p.Resource("products").ActOnAll("keep", nil)
	}, `"keep"`, "at most 10000", "10001 match")
}
