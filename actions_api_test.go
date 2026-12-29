package wheelhouse_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// acting counts what the actions of actionProducts do.
type acting struct{ ran, asked atomic.Int64 }

type actionProducts struct {
	resource.Base[testapp.Product]
	count *acting
}

func staffOnly() auth.Ability[testapp.User] {
	return func(_ context.Context, u *testapp.User) error { return auth.Allow(u.IsAdmin) }
}

// An archived product is in nobody's list.
func (actionProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: everyone,
		View:    func(*testapp.Product) auth.Ability[testapp.User] { return everyone() },
		Create:  staffOnly,
		Delete:  func(*testapp.Product) auth.Ability[testapp.User] { return staffOnly() },
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.Where("status", "!=", testapp.OutOfStock)
		},
	}
}

// A form of its own, so that records can be created.
func (actionProducts) Form() layout.Node { return formProducts{}.Form() }

func (p actionProducts) Actions() []action.Action {
	anyone := func(*testapp.Product) auth.Ability[testapp.User] {
		p.count.asked.Add(1)

		return everyone()
	}
	ran := func(message, to string) (action.Result, error) {
		p.count.ran.Add(1)

		return action.Result{Message: message, To: to}, nil
	}

	return []action.Action{
		action.Each("publish", func(ctx context.Context, product *testapp.Product, _ action.Input) (action.Result, error) {
			if product.Name == "held" {
				return action.Result{}, action.Refuse("It is held back.")
			}
			if err := model.Update(ctx, product, db.Values{"status": testapp.Live}); err != nil {
				return action.Result{}, err
			}

			return ran("Published.", "products/"+strconv.FormatInt(product.ID, 10))
		}).When(func(product *testapp.Product) bool { return product.Status == testapp.Draft }).Icon("mail").Can(anyone),
		action.Each("restock", func(ctx context.Context, product *testapp.Product, in action.Input) (action.Result, error) {
			quantity, err := in.Get[int64]("quantity")
			if err != nil {
				return action.Result{}, err
			}
			if err := model.Update(ctx, product, db.Values{"stock": product.Stock + quantity}); err != nil {
				return action.Result{}, err
			}

			return ran("", "")
		}).Single().Form(field.Number("quantity").Required().Min(1)).Can(anyone),
		action.Each("move", func(ctx context.Context, product *testapp.Product, in action.Input) (action.Result, error) {
			category, err := in.Get[int64]("category")
			if err != nil {
				return action.Result{}, err
			}
			if err := model.Update(ctx, product, db.Values{"category_id": category}); err != nil {
				return action.Result{}, err
			}

			return ran("", "")
		}).Form(field.BelongsTo("category").Required()).Danger().Confirm("Move it?").Label("Move to").Can(anyone),
		action.Page("sync", func(context.Context, action.Input) (action.Result, error) {
			return ran("Synced.", "")
		}).Can(everyone),
		action.Page("purge", func(context.Context, action.Input) (action.Result, error) {
			return ran("", "")
		}).Form(field.BelongsTo("category")).Can(staffOnly),
	}
}

const actionsBase = "/admin/api/v1/resources/products"

// actionShop is a panel with actions, signed in as an admin or not.
func actionShop(t *testing.T, admin bool, with ...laraveltest.Option) (*laraveltest.Client, *acting) {
	t.Helper()

	count := &acting{}
	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(_ context.Context, u *testapp.User) error { return auth.Allow(u.Name != "Outsider") }
		cfg.Resources = []resource.Resource{actionProducts{count: count}, teamCategories{}}
	}), with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value", IsAdmin: admin}
	seed(t, client, &user)

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), count
}

func drafted(t *testing.T, client *laraveltest.Client, names ...string) []string {
	t.Helper()

	var keys []string
	for _, name := range names {
		product := goods(name)
		product.Status = testapp.Draft
		seed(t, client, product)
		keys = append(keys, strconv.FormatInt(product.ID, 10))
	}

	return keys
}

func matchingBody(count int, more map[string]any) map[string]any {
	asked := map[string]any{"count": count, "left": count}
	for name, value := range more {
		asked[name] = value
	}

	return map[string]any{"_matching": asked}
}

func named(actions []api.Action) []string {
	out := []string{}
	for _, a := range actions {
		out = append(out, a.Name)
	}

	return out
}

func TestActionsAreDescribed(t *testing.T) {
	t.Parallel()

	client, _ := actionShop(t, true)
	keys := drafted(t, client, "saw")

	resources := get[api.Resource](t, client, "/resources/products")
	want := []api.Action{
		{Name: "publish", Label: "Publish", Icon: "mail", Bulk: true},
		{Name: "restock", Label: "Restock", Form: true},
		{Name: "move", Label: "Move to", Confirm: "Move it?", Danger: true, Form: true, Bulk: true},
	}
	if !slices.Equal(resources.Actions, want) {
		t.Errorf("actions: got %+v", resources.Actions)
	}
	if got := named(resources.PageActions); !slices.Equal(got, []string{"sync", "purge"}) || !resources.BulkDelete {
		t.Errorf("page actions %v, bulk delete %v", got, resources.BulkDelete)
	}
	item := get[api.Meta](t, client, "/meta").Navigation[0]
	if item.Singular != "Product" || !item.CanCreate || !slices.Equal(named(item.Actions), []string{"sync", "purge"}) {
		t.Errorf("menu: got %+v", item)
	}
	if got := get[api.RecordDetail](t, client, "/resources/products/records/"+keys[0]).Actions; !slices.Equal(got, []string{"publish", "restock", "move"}) {
		t.Errorf("record: got %v", got)
	}

	form := get[api.Form](t, client, "/resources/products/actions/restock/form")
	if len(form.Fields) != 1 || form.Fields[0].Name != "quantity" || !form.Fields[0].Required || form.Drafts {
		t.Errorf("form: got %+v", form)
	}
	seed(t, client, &testapp.Category{TeamID: 1, Name: "Tools"})
	if got := get[api.Options](t, client, "/resources/products/actions/move/options/category").Options; len(got) != 1 || got[0].Label != "Tools" {
		t.Errorf("options: got %+v", got)
	}
}

func TestAPageActionIsListedOnlyForThoseWhoMayRunIt(t *testing.T) {
	t.Parallel()

	client, count := actionShop(t, false)

	resources := get[api.Resource](t, client, "/resources/products")
	if got := named(resources.PageActions); !slices.Equal(got, []string{"sync"}) || resources.BulkDelete != true {
		t.Errorf("got %v", got)
	}
	item := get[api.Meta](t, client, "/meta").Navigation[0]
	if item.CanCreate || !slices.Equal(named(item.Actions), []string{"sync"}) {
		t.Errorf("menu: got %+v", item)
	}
	for what, res := range map[string]*webtest.Response{
		"form":    client.GetJSON(actionsBase + "/actions/purge/form"),
		"options": client.GetJSON(actionsBase + "/actions/purge/options/category"),
		"start":   client.PostJSON(actionsBase+"/actions/purge", map[string]any{}),
	} {
		if res.Status != http.StatusForbidden {
			t.Errorf("%s: got %d %s", what, res.Status, res.Body)
		}
	}
	if count.ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestRunningActionsOverTheAPI(t *testing.T) {
	t.Parallel()

	client, _ := actionShop(t, true)
	keys := drafted(t, client, "saw", "axe", "held")
	tools := testapp.Category{TeamID: 1, Name: "Tools"}
	seed(t, client, &tools)
	record := actionsBase + "/records/" + keys[0] + "/actions/"

	res := client.PostJSON(record+"restock", map[string]any{"quantity": "4"})
	res.AssertOK()
	if got := decode[api.ActionResult](t, res); got != (api.ActionResult{Message: "Restock: done."}) {
		t.Errorf("restock: got %+v", got)
	}
	client.PostJSON(record+"restock", map[string]any{"quantity": "0"}).AssertUnprocessable()
	client.WithPrecognition().PostJSON(record+"restock", map[string]any{"quantity": "1"}).AssertStatus(http.StatusNoContent)

	res = client.PostJSON(record+"publish", map[string]any{})
	if got := decode[api.ActionResult](t, res); got != (api.ActionResult{Message: "Published.", To: "products/" + keys[0]}) {
		t.Errorf("publish: got %d %+v", res.Status, got)
	}
	if got := decode[api.ActionResult](t, client.PostJSON(actionsBase+"/actions/sync", map[string]any{})); got.Message != "Synced." {
		t.Errorf("sync: got %+v", got)
	}

	res = client.PostJSON(actionsBase+"/actions/publish/selection", map[string]any{"_keys": keys})
	res.AssertOK()
	got := decode[api.BulkResult](t, res)
	if got.Done != 1 || got.NotApplicable != 1 || got.Handled != 3 || len(got.Failures) != 1 || got.Failures[0] != (api.BulkFailure{Key: keys[2], Title: "held", Message: "It is held back."}) {
		t.Errorf("selection: got %+v", got)
	}
	for _, field := range []string{`"rest":[]`, `"next":""`, `"stopped":false`, `"not_applicable":1`} {
		if !strings.Contains(res.Body, field) {
			t.Errorf("selection: no %s in %s", field, res.Body)
		}
	}

	moving := matchingBody(2, nil)
	moving["category"] = tools.ID
	res = client.PostJSON(actionsBase+"/actions/move/selection", moving)
	if res.Status != http.StatusConflict || decode[api.Recounted](t, res).Count != 3 {
		t.Errorf("recounted: got %d %s", res.Status, res.Body)
	}
	body := matchingBody(1, map[string]any{"search": "axe"})
	body["category"] = tools.ID
	res = client.PostJSON(actionsBase+"/actions/move/selection", body)
	res.AssertOK()
	if got := decode[api.BulkResult](t, res); got.Done != 1 {
		t.Errorf("matching: got %+v", got)
	}

	res = client.PostJSON(actionsBase+"/actions/delete/selection", map[string]any{"_keys": keys[1:]})
	res.AssertOK()
	if got := decode[api.BulkResult](t, res); got.Done != 2 {
		t.Errorf("delete: got %+v", got)
	}
}

func TestActionsAreRefusedLikeEverythingElse(t *testing.T) {
	t.Parallel()

	client, count := actionShop(t, true)
	keys := drafted(t, client, "saw")
	gone := goods("gone")
	seed(t, client, gone)
	outside := strconv.FormatInt(gone.ID, 10)

	for what, res := range map[string]*webtest.Response{
		"an unknown resource":            client.PostJSON("/admin/api/v1/resources/nothing/actions/sync", map[string]any{}),
		"an unknown action":              client.PostJSON(actionsBase+"/records/"+keys[0]+"/actions/nothing", map[string]any{}),
		"an unknown action's form":       client.GetJSON(actionsBase + "/actions/nothing/form"),
		"a record outside the scope":     client.PostJSON(actionsBase+"/records/"+outside+"/actions/publish", map[string]any{}),
		"a page action on a record":      client.PostJSON(actionsBase+"/records/"+keys[0]+"/actions/sync", map[string]any{}),
		"a record's action on its own":   client.PostJSON(actionsBase+"/actions/publish", map[string]any{}),
		"a selection of a page action":   client.PostJSON(actionsBase+"/actions/sync/selection", map[string]any{"_keys": keys}),
		"a selection of an unknown one":  client.PostJSON(actionsBase+"/actions/nothing/selection", map[string]any{"_keys": keys}),
		"options of a plain field":       client.GetJSON(actionsBase + "/actions/restock/options/quantity"),
		"options of an action with none": client.GetJSON(actionsBase + "/actions/publish/options/category"),
	} {
		if res.Status != http.StatusNotFound {
			t.Errorf("%s: got %d %s", what, res.Status, res.Body)
		}
	}

	outsider := testapp.User{Name: "Outsider", Email: "out@example.com", IsAdmin: true}
	seed(t, client, &outsider)
	guest := client.NewBrowser().WithHeader("Sec-Fetch-Site", "same-origin")
	for _, at := range []string{"/records/" + keys[0] + "/actions/publish", "/actions/sync", "/actions/publish/selection", "/actions/delete/selection"} {
		if res := guest.PostJSON(actionsBase+at, map[string]any{"_keys": keys}); res.Status != http.StatusUnauthorized {
			t.Errorf("a guest, %s: got %d", at, res.Status)
		}
		if res := client.ActingAs(&outsider).PostJSON(actionsBase+at, map[string]any{"_keys": keys}); res.Status != http.StatusForbidden {
			t.Errorf("an outsider, %s: got %d", at, res.Status)
		}
	}
	if count.ran.Load() != 0 {
		t.Errorf("ran %d times", count.ran.Load())
	}
}

type closedProducts struct{ actionProducts }

func (closedProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny:    staffOnly,
		View:       func(*testapp.Product) auth.Ability[testapp.User] { return everyone() },
		AllRecords: true,
	}
}

func TestActionsNeedTheList(t *testing.T) {
	t.Parallel()

	count := &acting{}
	client := panelOf(t, []resource.Resource{closedProducts{actionProducts{count: count}}, teamCategories{}})
	keys := drafted(t, client, "saw")

	for _, at := range []string{"/records/" + keys[0] + "/actions/publish", "/actions/sync", "/actions/publish/selection", "/actions/delete/selection"} {
		if res := client.PostJSON(actionsBase+at, map[string]any{"_keys": keys}); res.Status != http.StatusForbidden {
			t.Errorf("%s: got %d %s", at, res.Status, res.Body)
		}
	}
	if count.ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestAnActionNeedsPostAndCSRF(t *testing.T) {
	t.Parallel()

	client, count := actionShop(t, true)
	keys := drafted(t, client, "saw")
	other := client.WithHeader("Sec-Fetch-Site", "cross-site")

	for _, at := range []string{"/records/" + keys[0] + "/actions/publish", "/actions/sync", "/actions/publish/selection", "/actions/delete/selection"} {
		res := other.PostJSON(actionsBase+at, map[string]any{"_keys": keys})
		if res.Status != http.StatusForbidden || res.Header.Get("X-CSRF-Error") != "token-mismatch" {
			t.Errorf("cross-site %s: got %d %s", at, res.Status, res.Body)
		}
		if res := client.GetJSON(actionsBase + at); res.Status != http.StatusNotFound && res.Status != http.StatusMethodNotAllowed {
			t.Errorf("get %s: got %d %s", at, res.Status, res.Body)
		}
	}
	if count.ran.Load() != 0 {
		t.Error("it ran")
	}
}

func TestTheSelectionsShapeIsChecked(t *testing.T) {
	t.Parallel()

	client, count := actionShop(t, true)
	keys := drafted(t, client, "saw")
	many := make([]string, 101)
	for i := range many {
		many[i] = strconv.Itoa(i + 1)
	}
	filters := make([]string, 101)
	for i := range filters {
		filters[i] = "status:draft"
	}
	both := matchingBody(1, nil)
	both["_keys"] = keys

	for what, body := range map[string]map[string]any{
		"neither":               {},
		"both":                  both,
		"101 keys":              {"_keys": many},
		"a long key":            {"_keys": []string{strings.Repeat("9", 256)}},
		"a negative count":      matchingBody(-1, nil),
		"an unknown filter":     matchingBody(1, map[string]any{"filter": []string{"nope:1"}}),
		"too many filters":      matchingBody(1, map[string]any{"filter": filters}),
		"a long search":         matchingBody(1, map[string]any{"search": strings.Repeat("a", 101)}),
		"a long after":          matchingBody(1, map[string]any{"after": strings.Repeat("9", 256)}),
		"keys that are numbers": {"_keys": []int{1}},
	} {
		res := client.PostJSON(actionsBase+"/actions/publish/selection", body)
		if res.Status != http.StatusUnprocessableEntity && res.Status != http.StatusBadRequest {
			t.Errorf("%s: got %d %s", what, res.Status, res.Body)
		}
	}
	client.WithPrecognition().PostJSON(actionsBase+"/actions/publish/selection", map[string]any{"_keys": keys}).AssertStatus(http.StatusBadRequest)
	if count.ran.Load() != 0 {
		t.Errorf("ran %d times", count.ran.Load())
	}
}

func TestNoActionAnswerHoldsASecret(t *testing.T) {
	t.Parallel()

	client, _ := actionShop(t, true)
	token := "api-token-value"
	product := goods("saw")
	product.Status, product.APIToken, product.CostNote = testapp.Draft, &token, "cost-note-value"
	seed(t, client, product)
	key := strconv.FormatInt(product.ID, 10)

	for what, res := range map[string]*webtest.Response{
		"resource":  client.GetJSON(actionsBase),
		"meta":      client.GetJSON("/admin/api/v1/meta"),
		"form":      client.GetJSON(actionsBase + "/actions/move/form"),
		"options":   client.GetJSON(actionsBase + "/actions/move/options/category"),
		"selection": client.PostJSON(actionsBase+"/actions/publish/selection", map[string]any{"_keys": []string{key}}),
		"record":    client.PostJSON(actionsBase+"/records/"+key+"/actions/publish", map[string]any{}),
		"delete":    client.PostJSON(actionsBase+"/actions/delete/selection", map[string]any{"_keys": []string{key}}),
	} {
		for _, secret := range []string{"hashed-password-value", token, "cost-note-value", "api_token", "password"} {
			if strings.Contains(res.Body, secret) {
				t.Errorf("%s holds %q: %s", what, secret, res.Body)
			}
		}
	}
}

func TestTheListRunsNoAbilityForEachRow(t *testing.T) {
	t.Parallel()

	var queries atomic.Int64
	client, count := actionShop(t, true, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.QueryListener = func(context.Context, db.ExecutedQuery) { queries.Add(1) }
	}))
	listed := func() int64 {
		before := queries.Load()
		get[api.Records](t, client, "/resources/products/records")

		return queries.Load() - before
	}
	drafted(t, client, "one")
	// With APP_DEBUG the first list also reads the table's indexes, once.
	listed()
	one := listed()
	drafted(t, client, "two", "three", "four", "five")

	if five := listed(); five != one || count.asked.Load() != 0 {
		t.Errorf("%d queries for one row, %d for five, %d abilities asked", one, five, count.asked.Load())
	}
}

type oneByOne struct {
	resource.Base[testapp.Category]
}

func (oneByOne) Meta() resource.Meta { return resource.Meta{NoBulkDelete: true} }

type readOnlyTags struct{ resource.Base[testapp.Tag] }

func (readOnlyTags) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{ViewAny: everyone, AllRecords: true}
}

func TestDeletingIsDescribedApartFromSelections(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{oneByOne{}, readOnlyTags{}}
	}))
	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "hashed-password-value"}
	seed(t, client, &user)
	client = client.ActingAs(&user)

	if got := get[api.Resource](t, client, "/resources/categories"); !got.CanDelete || got.BulkDelete {
		t.Errorf("one at a time: delete %v, bulk %v", got.CanDelete, got.BulkDelete)
	}
	if got := get[api.Resource](t, client, "/resources/tags"); got.CanDelete || got.BulkDelete {
		t.Errorf("read only: delete %v, bulk %v", got.CanDelete, got.BulkDelete)
	}
}
