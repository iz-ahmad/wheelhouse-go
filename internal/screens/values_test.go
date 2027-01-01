package screens_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/routing"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	recordspkg "github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type teamCategories struct {
	resource.Base[testapp.Category]
}

func (teamCategories) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Category]{
		ViewAny: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return nil }
		},
		Scope: func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.WhereEq("team_id", 1)
		},
	}
}

type meetings struct {
	resource.Base[testapp.Meeting]
	form layout.Node
}

func (m meetings) Form() layout.Node { return m.form }

func everyKind() meetings {
	return meetings{form: layout.Stack(
		field.Text("name"),
		field.Textarea("note"),
		field.DateTime("starts_at"),
		field.Number("ratio"),
		field.Number("seats"),
		field.Money("fee"),
		field.Toggle("online"),
		field.Money("deposit").Currency("EUR"),
	)}
}

func allOfProduct() products {
	return inForm(
		field.Text("name"),
		field.Textarea("description"),
		field.Select("status"),
		field.Money("price"),
		field.BelongsTo("category"),
		field.Decimal("weight"),
		field.Number("stock"),
		field.Toggle("active"),
		field.Date("released_on"),
	)
}

type answer struct {
	status int
	values map[string]any
	errors map[string]string
}

// form serves a screen's checks, as the create and update endpoints will.
type form struct {
	client *laraveltest.Client
	screen *screens.Screen
}

func serveForm(t *testing.T, r resource.Resource, others ...resource.Resource) form {
	t.Helper()

	screen := build(t, append([]resource.Resource{r}, others...)...)[0]
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Routes.Bare = func(route *routing.Router, _ *config.Config) {
			route.JSON().Post("/check/{key}", func(r *web.Request) *web.Response {
				r = r.WithContext(auth.WithUser(r, &testapp.User{ID: 1, IsAdmin: true}))
				var current any
				if key := r.PathValue("key"); key != "new" {
					found, err := screen.Source.Find(r, records(), key, false)
					if err != nil {
						return web.Fail(err)
					}
					current = found
				}
				values, err := screen.Checked(r, current, nil)
				if err != nil {
					return web.Fail(err)
				}

				return web.JSON(values)
			})
		}
	}))

	return form{client: client, screen: screen}
}

func (f form) send(t *testing.T, key string, body map[string]any) answer {
	t.Helper()

	res := f.client.PostJSON("/check/"+key, body)
	got := answer{status: res.Status, errors: map[string]string{}}
	var decoded struct {
		Errors map[string][]string `json:"errors"`
	}
	switch res.Status {
	case http.StatusOK:
		if err := json.Unmarshal([]byte(res.Body), &got.values); err != nil {
			t.Fatal(err)
		}
	case http.StatusUnprocessableEntity:
		if err := json.Unmarshal([]byte(res.Body), &decoded); err != nil {
			t.Fatal(err)
		}
		for name, messages := range decoded.Errors {
			got.errors[name] = strings.Join(messages, " ")
		}
	default:
		t.Fatalf("got %d: %s", res.Status, res.Body)
	}

	return got
}

// The values a record's form shows, as a page would send them back.
func (f form) shown(t *testing.T, key string) map[string]any {
	t.Helper()

	found, err := f.screen.Source.Find(f.client.Context(), records(), key, false)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{}
	for name, value := range f.screen.Values(reflect.ValueOf(found).Elem()) {
		body[name] = value.Value
	}

	return body
}

func stored[T any](t *testing.T, f form, record *T) string {
	t.Helper()

	if err := model.Create(f.client.Context(), record); err != nil {
		t.Fatal(err)
	}

	return strconvKey(reflect.ValueOf(record).Elem().FieldByName("ID").Int())
}

func TestEveryKindRoundTrips(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 4, 5, 6, 7, 123456000, time.UTC)
	note, ratio, online, deposit := "  two\r\nlines ", 0.1, false, int64(5)
	weight, released := numeric.MustParse("9.950"), date.Of(at)

	f := serveForm(t, everyKind())
	full := stored(t, f, &testapp.Meeting{
		Name: "full", Note: &note, StartsAt: &at, Ratio: &ratio, Seats: 3,
		Fee: testapp.Fee{Amount: 995, Currency: "EUR"}, Online: &online, Deposit: &deposit,
	})
	empty := stored(t, f, &testapp.Meeting{Name: "empty", Fee: testapp.Fee{Amount: 0, Currency: "JPY"}})
	for name, key := range map[string]string{"full": full, "empty": empty} {
		got := f.send(t, key, f.shown(t, key))
		if got.status != http.StatusOK || len(got.values) != 0 {
			t.Errorf("%s: got %d %v %v, want no change", name, got.status, got.values, got.errors)
		}
	}

	shown := f.shown(t, full)
	for name, want := range map[string]string{"fee": "9.95", "fee_currency": "EUR", "deposit": "0.05", "seats": "3", "ratio": "0.1", "online": "false"} {
		if got := shown[name].(*string); got == nil || *got != want {
			t.Errorf("%s: got %v, want %q", name, got, want)
		}
	}
	if got := shown["starts_at"].(*string); got == nil || !strings.HasPrefix(*got, "2026-03-04T05:06:07") {
		t.Errorf("starts_at: got %v", got)
	}

	p := serveForm(t, allOfProduct(), resource.Of[testapp.Category]())
	category := testapp.Category{TeamID: 1, Name: "c"}
	if err := model.Create(p.client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	key := stored(t, p, &testapp.Product{
		Name: "p", Status: testapp.Live, Price: testapp.Money{Amount: 1000, Currency: "KWD"},
		CategoryID: &category.ID, Weight: &weight, Stock: 2, ReleasedOn: &released,
	})
	if got := p.send(t, key, p.shown(t, key)); got.status != http.StatusOK || len(got.values) != 0 {
		t.Errorf("product: got %d %v %v, want no change", got.status, got.values, got.errors)
	}

	changed := p.shown(t, key)
	changed["stock"], changed["weight"], changed["description"] = "3", "", ""
	got := p.send(t, key, changed)
	if want := map[string]any{"stock": float64(3), "weight": nil}; !reflect.DeepEqual(got.values, want) {
		t.Errorf("a change: got %#v %v", got.values, got.errors)
	}
}

func TestWhatANewRecordIsGiven(t *testing.T) {
	t.Parallel()

	f := serveForm(t, everyKind())
	got := f.send(t, "new", map[string]any{
		"name": "n", "note": "", "starts_at": "2026-03-04T11:06:07+06:00", "ratio": "1.5", "seats": "200",
		"fee": "12", "fee_currency": "EUR", "online": "", "deposit": "",
	})

	want := map[string]any{
		"name": "n", "note": nil, "starts_at": "2026-03-04T05:06:07Z", "ratio": 1.5, "seats": float64(200),
		"fee_amount": float64(1200), "fee_currency": "EUR", "online": nil, "deposit": nil,
	}
	if got.status != http.StatusOK || !maps.Equal(got.values, want) {
		t.Errorf("got %d %#v %v", got.status, got.values, got.errors)
	}
}

func TestWhatEachRuleRefuses(t *testing.T) {
	t.Parallel()

	f := serveForm(t, inForm(
		field.Text("name").Required().Min(2).Max(5).Regex(`^[a-z]+$`, "Lowercase letters only.").Unique(),
		field.Textarea("description").Label("SKU").Rules(rule.Alpha),
		field.Select("status"),
		field.BelongsTo("category"),
		field.Decimal("weight").Min(1).Max(10),
		field.Number("stock").Max(10),
		field.Toggle("active"),
		field.Date("released_on"),
		field.Money("price").Currency("EUR", "JPY"),
	), teamCategories{})
	ctx := f.client.Context()
	mine, theirs := testapp.Category{TeamID: 1, Name: "mine"}, testapp.Category{TeamID: 2, Name: "theirs"}
	for _, c := range []*testapp.Category{&mine, &theirs} {
		if err := model.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	stored(t, f, &testapp.Product{Name: "taken", Status: testapp.Live, Price: testapp.Money{Currency: "EUR"}})

	good := map[string]any{"name": "fine", "status": "live", "price": "1", "price_currency": "EUR", "stock": "1", "active": "true"}
	for _, tt := range []struct {
		field, value, want string
	}{
		{"name", "", "The name field is required."},
		{"name", "a", "The name field must be at least 2 characters."},
		{"name", "abcdef", "The name field must not be greater than 5 characters."},
		{"name", "AB", "Lowercase letters only."},
		{"name", "taken", "The name has already been taken."},
		{"description", "a1", "The SKU field must only contain letters."},
		{"status", "gone", "The selected status is invalid."},
		{"status", "", "The status field is required."},
		{"category", strconvKey(theirs.ID), "The selected category is invalid."},
		{"category", "999999", "The selected category is invalid."},
		{"category", "x", "The category field must be an integer."},
		{"weight", "0.5", "The weight field must be at least 1."},
		{"weight", "11", "The weight field must not be greater than 10."},
		{"weight", "a", "The weight field must be a number."},
		{"stock", "11", "The stock field must not be greater than 10."},
		{"stock", "1.5", "The stock field must be an integer."},
		{"stock", "", "The stock field is required."},
		{"active", "perhaps", "The active field must be true or false."},
		{"released_on", "tomorrow", "The released on field must be a valid date."},
		{"price_currency", "USD", "The selected price currency is invalid."},
	} {
		body := maps.Clone(good)
		body[tt.field] = tt.value
		got := f.send(t, "new", body)
		if got.status != http.StatusUnprocessableEntity || got.errors[tt.field] != tt.want || len(got.errors) != 1 {
			t.Errorf("%s=%q: got %d %v, want %q", tt.field, tt.value, got.status, got.errors, tt.want)
		}
	}
	good["category"] = strconvKey(mine.ID)
	if got := f.send(t, "new", good); got.status != http.StatusOK {
		t.Errorf("a good record: got %d %v", got.status, got.errors)
	}
}

func TestAValueMayStayWhatTheRecordHas(t *testing.T) {
	t.Parallel()

	f := serveForm(t, inForm(
		field.Text("name").Unique(), field.Select("status").Options(testapp.Draft), field.BelongsTo("category"),
		field.Money("price").Currency("EUR"), field.Number("stock"),
	), teamCategories{})
	theirs := testapp.Category{TeamID: 2, Name: "theirs"}
	if err := model.Create(f.client.Context(), &theirs); err != nil {
		t.Fatal(err)
	}
	key := stored(t, f, &testapp.Product{
		Name: "old", Status: testapp.OutOfStock, Price: testapp.Money{Amount: 1005, Currency: "BHD"}, CategoryID: &theirs.ID,
	})

	body := f.shown(t, key)
	body["stock"] = "4"
	if got := f.send(t, key, body); got.status != http.StatusOK || !maps.Equal(got.values, map[string]any{"stock": float64(4)}) {
		t.Errorf("got %d %v %v", got.status, got.values, got.errors)
	}
}

func TestMoneyFollowsItsCurrency(t *testing.T) {
	t.Parallel()

	iso := serveForm(t, inForm(field.Text("name"), field.Money("price")))
	cents := serveForm(t, inForm(field.Text("name"), field.Money("price").Cents()))
	small := serveForm(t, everyKind())

	for _, tt := range []struct {
		form             form
		amount, currency string
		want             float64
		refused          string
	}{
		{iso, "9.95", "EUR", 995, ""},
		{iso, "-0.05", "EUR", -5, ""},
		{iso, "9.950", "EUR", 995, ""},
		{iso, "995", "JPY", 995, ""},
		{iso, "9.95", "JPY", 0, "The price field must have 0 decimal places."},
		{iso, "9.955", "EUR", 0, "The price field must have 0-2 decimal places."},
		{iso, "9.950", "KWD", 9950, ""},
		{cents, "12.50", "KWD", 1250, ""},
		{cents, "12.505", "KWD", 0, "The price field must have 0-2 decimal places."},
		{iso, "100000000000000000000", "EUR", 0, "The price field is out of range."},
		{iso, "1", "euro", 0, "The selected price currency is invalid."},
		{iso, "1", "", 0, "The price currency field is required."},
		{iso, "", "EUR", 0, "The price field is required."},
	} {
		got := tt.form.send(t, "new", map[string]any{"name": "n", "price": tt.amount, "price_currency": tt.currency})
		message := got.errors["price"] + got.errors["price_currency"]
		if tt.refused == "" && (got.status != http.StatusOK || got.values["price_amount"] != tt.want) {
			t.Errorf("%s %s: got %v %v", tt.amount, tt.currency, got.values, got.errors)
		}
		if tt.refused != "" && message != tt.refused {
			t.Errorf("%s %s: got %q, want %q", tt.amount, tt.currency, message, tt.refused)
		}
	}

	over := small.send(t, "new", map[string]any{"name": "n", "seats": "1", "fee": "327.68", "fee_currency": "EUR"})
	if over.errors["fee"] != "The fee field is out of range." {
		t.Errorf("int16: got %v %v", over.values, over.errors)
	}
}

func TestTheVersionChangesOnlyWithTheForm(t *testing.T) {
	t.Parallel()

	f := serveForm(t, inForm(field.Text("name"), field.Textarea("description"), field.Money("price"), field.DateTime("created_at").ReadOnly()))
	key := stored(t, f, &testapp.Product{Name: "v", Status: testapp.Live, Price: testapp.Money{Amount: 1, Currency: "EUR"}})
	ctx := f.client.Context()
	version := func() string {
		found, err := f.screen.Source.Find(ctx, records(), key, false)
		if err != nil {
			t.Fatal(err)
		}

		return f.screen.Version(reflect.ValueOf(found).Elem())
	}
	change := func(column string, value any) string {
		found, err := f.screen.Source.Find(ctx, records(), key, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.screen.Source.Update(ctx, found, map[string]any{column: value}); err != nil {
			t.Fatal(err)
		}

		return version()
	}

	first := version()
	if len(first) != 64 || version() != first {
		t.Errorf("got %q, then %q", first, version())
	}
	if got := change("stock", 9); got != first {
		t.Error("a column outside the form changed the version")
	}
	empty := change("description", "")
	if empty == first {
		t.Error("null and empty have one version")
	}
	if change("price_currency", "USD") == empty {
		t.Error("the currency didn't change the version")
	}
}

func TestAHiddenFieldIsNeitherCheckedNorWritten(t *testing.T) {
	t.Parallel()

	f := serveForm(t, inForm(
		field.Text("name"),
		field.Select("status"),
		field.Number("stock").VisibleWhen(cond.Eq("status", testapp.Live)),
		field.Textarea("description").Required().VisibleWhen(cond.Gt("stock", 0)),
		field.Toggle("active").ReadOnly(),
		field.Date("released_on").OnlyOnCreate(),
	))

	got := f.send(t, "new", map[string]any{"name": "n", "status": "draft", "stock": "not a number", "description": "", "released_on": "2026-01-02", "active": "true"})
	want := map[string]any{"name": "n", "status": "draft", "released_on": "2026-01-02"}
	if got.status != http.StatusOK || !maps.Equal(got.values, want) {
		t.Errorf("hidden: got %d %v %v", got.status, got.values, got.errors)
	}
	got = f.send(t, "new", map[string]any{"name": "n", "status": "live", "stock": "1", "description": ""})
	if !slices.Equal(slices.Collect(maps.Keys(got.errors)), []string{"description"}) {
		t.Errorf("shown: got %d %v", got.status, got.errors)
	}

	key := stored(t, f, &testapp.Product{Name: "old", Status: testapp.Draft, Stock: 5, Price: testapp.Money{Currency: "EUR"}})
	got = f.send(t, key, map[string]any{"name": "new", "status": "draft", "stock": "7", "released_on": "2026-01-02", "active": "true"})
	if !maps.Equal(got.values, map[string]any{"name": "new"}) {
		t.Errorf("editing: got %d %v %v", got.status, got.values, got.errors)
	}
}

func TestAConditionReadsALargeNumberAsWritten(t *testing.T) {
	t.Parallel()

	f := serveForm(t, inForm(
		field.Number("stock"),
		field.Textarea("description").VisibleWhen(cond.Eq("stock", 1000000)),
	))

	got := f.send(t, "new", map[string]any{"stock": 1000000, "description": "shown"})

	if got.values["description"] != "shown" {
		t.Errorf("got %d %v %v", got.status, got.values, got.errors)
	}
}

func TestTextLosesWhatNoDatabaseStores(t *testing.T) {
	t.Parallel()

	f := serveForm(t, inForm(field.Text("name"), field.Textarea("description")))

	got := f.send(t, "new", map[string]any{"name": "a\x00b", "description": "\x00"})

	if got.values["name"] != "ab" || got.values["description"] != nil {
		t.Errorf("got %d %v %v", got.status, got.values, got.errors)
	}
}

func records() recordspkg.Scope { return recordspkg.Everything }

func strconvKey(id int64) string { return strconv.FormatInt(id, 10) }
