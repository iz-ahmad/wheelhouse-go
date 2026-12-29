package wheelhouse_test

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type exportedProducts struct{ resource.Base[testapp.Product] }

// A product with 100 or more in stock is nobody's, and only staff export.
func (exportedProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: everyone,
		Export:  staffOnly,
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.Where("stock", "<", int64(100))
		},
	}
}

func (exportedProducts) Table() []column.Column {
	return []column.Column{column.Text("name").Sortable().Searchable(), column.Number("stock")}
}

func (exportedProducts) Filters() []filter.Filter {
	return []filter.Filter{filter.NumberRange("stock")}
}

type unsureExports struct{ resource.Base[testapp.Tag] }

func (unsureExports) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Tag]{
		ViewAny: everyone,
		Export: func() auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error { return errors.New("the permissions are down") }
		},
		AllRecords: true,
	}
}

type hiddenExports struct{ resource.Base[testapp.Note] }

func (hiddenExports) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Note]{
		ViewAny: staffOnly, Export: everyone, AllRecords: true,
	}
}

const exportsBase = "/admin/api/v1/resources/"

// exportShop is a panel with four products, one of them nobody's.
func exportShop(t *testing.T, admin bool, configure func(*settings), with ...laraveltest.Option) (*laraveltest.Client, []string) {
	t.Helper()

	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(_ context.Context, u *testapp.User) error { return auth.Allow(u.Name != "Outsider") }
		cfg.Resources = []resource.Resource{exportedProducts{}, teamCategories{}, unsureExports{}, hiddenExports{}}
		if configure != nil {
			configure(cfg)
		}
	}, with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com", IsAdmin: admin}
	seed(t, client, &user)

	var keys []string
	for i, name := range []string{"chair", "table", "desk", "hidden"} {
		product := goods(name)
		product.Stock = int64(i + 1)
		if name == "hidden" {
			product.Stock = 500
		}
		seed(t, client, product)
		keys = append(keys, strconv.FormatInt(product.ID, 10))
	}

	return client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin"), keys
}

// names are the first values of a CSV export's rows, without the headings.
func names(t *testing.T, res *webtest.Response) []string {
	t.Helper()

	res.AssertOK()
	rows, err := csv.NewReader(strings.NewReader(res.Body)).ReadAll()
	if err != nil {
		t.Fatalf("%v: %s", err, res.Body)
	}
	var out []string
	for _, row := range rows[1:] {
		out = append(out, row[0])
	}

	return out
}

var asCSV = map[string]any{"format": "csv"}

func TestExportingAList(t *testing.T) {
	t.Parallel()

	client, keys := exportShop(t, true, nil)
	today := date.Now(client.Context()).Format(time.DateOnly)

	res := client.PostJSON(exportsBase+"products/export?sort=name", asCSV)

	res.AssertOK()
	if res.Body != "Name,Stock\r\nchair,1\r\ndesk,3\r\ntable,2\r\n" {
		t.Errorf("got %q", res.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":           "text/csv; charset=utf-8",
		"Content-Disposition":    `attachment; filename="products-` + today + `.csv"`,
		"X-Content-Type-Options": "nosniff",
	} {
		if got := res.Header.Get(header); got != want {
			t.Errorf("%s: got %q, want %q", header, got, want)
		}
	}
	if got := res.Header.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("Cache-Control: got %q", got)
	}

	for query, want := range map[string][]string{
		"?sort=-name&search=a":        {"table", "chair"},
		"?sort=name&filter=stock:2..": {"desk", "table"},
		"?sort=nope":                  {"chair", "table", "desk"},
	} {
		got := names(t, client.PostJSON(exportsBase+"products/export"+query, asCSV))
		if query == "?sort=nope" {
			slices.Sort(got)
			slices.Sort(want)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", query, got, want)
		}
	}

	got := client.PostJSON(exportsBase+"products/export?search=nothing", map[string]any{"format": "csv", "keys": []string{keys[1], keys[3], "nope"}, "columns": []string{"name"}})
	if got.Body != "Name\r\ntable\r\n" {
		t.Errorf("a selection: got %q", got.Body)
	}

	excel := client.PostJSON(exportsBase+"products/export", map[string]any{"format": "xlsx"})
	excel.AssertOK()
	if got := excel.Header.Get("Content-Type"); got != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" || !strings.HasPrefix(excel.Body, "PK") {
		t.Errorf("xlsx: got %q and %d bytes", got, len(excel.Body))
	}
}

func TestAnExportNeedsItsAbility(t *testing.T) {
	t.Parallel()

	admin, _ := exportShop(t, true, nil)
	staff, _ := exportShop(t, false, nil)

	for name, tt := range map[string]struct {
		client   *laraveltest.Client
		slug     string
		status   int
		offered  bool
		resource bool
	}{
		"allowed":               {admin, "products", http.StatusOK, true, true},
		"refused":               {staff, "products", http.StatusForbidden, false, true},
		"nobody's":              {admin, "categories", http.StatusForbidden, false, true},
		"a failing check":       {admin, "tags", http.StatusInternalServerError, false, false},
		"a list they can't see": {staff, "notes", http.StatusForbidden, false, false},
	} {
		res := tt.client.PostJSON(exportsBase+tt.slug+"/export", asCSV)
		if res.Status != tt.status {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
		if tt.status != http.StatusOK && strings.Contains(res.Body, "Name") {
			t.Errorf("%s: it still sent records: %s", name, res.Body)
		}
		if !tt.resource {
			continue
		}
		if got := get[api.Resource](t, tt.client, "/resources/"+tt.slug).CanExport; got != tt.offered {
			t.Errorf("%s: can_export is %v", name, got)
		}
	}
	if res := admin.GetJSON(exportsBase + "tags"); res.Status != http.StatusInternalServerError {
		t.Errorf("a failing check: the resource answers %d", res.Status)
	}

	open, _ := exportShop(t, false, func(cfg *settings) {
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{resource.Of[testapp.Product]()}
	})
	if !get[api.Resource](t, open, "/resources/products").CanExport {
		t.Error("AllowAll: not offered")
	}
	open.PostJSON(exportsBase+"products/export", asCSV).AssertOK()
}

func TestAnExportIsRefusedLikeEverythingElse(t *testing.T) {
	t.Parallel()

	client, _ := exportShop(t, true, nil)
	outsider := testapp.User{Name: "Outsider", Email: "out@example.com", IsAdmin: true}
	seed(t, client, &outsider)
	guest := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{exportedProducts{}}
	}).WithHeader("Sec-Fetch-Site", "same-origin")
	path := exportsBase + "products/export"

	for name, tt := range map[string]struct {
		res  *webtest.Response
		want int
	}{
		"a guest":          {guest.PostJSON(path, asCSV), http.StatusUnauthorized},
		"no CanAccess":     {client.ActingAs(&outsider).PostJSON(path, asCSV), http.StatusForbidden},
		"another site":     {client.WithHeader("Sec-Fetch-Site", "cross-site").PostJSON(path, asCSV), http.StatusForbidden},
		"a link":           {client.GetJSON(path), http.StatusNotFound},
		"no such resource": {client.PostJSON(exportsBase+"nope/export", asCSV), http.StatusNotFound},
	} {
		if tt.res.Status != tt.want {
			t.Errorf("%s: got %d %s", name, tt.res.Status, tt.res.Body)
		}
	}
}

func TestAnExportOverTheLimitIsRefused(t *testing.T) {
	t.Parallel()

	client, keys := exportShop(t, true, func(cfg *settings) { cfg.Exports.Direct = 2 })
	path := exportsBase + "products/export"
	want := "More than 2 records match. Narrow the list with filters or a search, and export again."

	for name, res := range map[string]*webtest.Response{
		"the list":    client.PostJSON(path, asCSV),
		"a selection": client.PostJSON(path, map[string]any{"format": "csv", "keys": keys[:3]}),
	} {
		res.AssertUnprocessable().AssertJSONPath("errors.export.0", want)
		if res.Header.Get("Content-Disposition") != "" {
			t.Errorf("%s: a file was started", name)
		}
	}
	if got := names(t, client.PostJSON(path+"?filter=stock:2..", asCSV)); len(got) != 2 {
		t.Errorf("narrowed: got %v", got)
	}
}

func TestAnExportsShapeIsChecked(t *testing.T) {
	t.Parallel()

	client, keys := exportShop(t, true, nil)
	path := exportsBase + "products/export"
	many := func(n int) []string {
		return slices.Repeat([]string{"name"}, n)
	}

	for name, tt := range map[string]struct {
		query string
		body  any
		field string
	}{
		"no format":         {"", map[string]any{}, "format"},
		"another format":    {"", map[string]any{"format": "pdf"}, "format"},
		"too many columns":  {"", map[string]any{"format": "csv", "columns": many(201)}, "columns"},
		"too many keys":     {"", map[string]any{"format": "csv", "keys": slices.Repeat(keys[:1], 101)}, "keys"},
		"no column we know": {"", map[string]any{"format": "csv", "columns": []string{"gone"}}, ""},
		"a long search":     {"?search=" + strings.Repeat("a", 101), asCSV, "search"},
		"too many filters":  {"?" + strings.Repeat("filter=stock:1..&", 101), asCSV, "filter"},
	} {
		res := client.PostJSON(path+tt.query, tt.body)
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)

			continue
		}
		if tt.field != "" {
			res.AssertInvalid(tt.field)
		}
	}
	for name, body := range map[string]string{"a list": `[]`, "not JSON": `{`, "a number for keys": `{"format":"csv","keys":1}`} {
		if res := client.PostBody(path, "application/json", []byte(body)); res.Status < 400 || res.Status >= 500 {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
	}

	// A key that can't be one of the model's is left out.
	res := client.PostJSON(path, map[string]any{"format": "csv", "keys": []string{"abc", strings.Repeat("9", 300), "-1"}})
	if res.Status != http.StatusOK || res.Body != "Name,Stock\r\n" {
		t.Errorf("keys of no record: got %d %q", res.Status, res.Body)
	}
}

type exportedIndex struct{ indexedProducts }

func (exportedIndex) Policy() policy.Policy {
	return policy.For[testapp.User, indexedProduct]{ViewAny: everyone, Export: everyone, AllRecords: true}
}

func TestAnExportNeedsTheSearchService(t *testing.T) {
	t.Parallel()

	stub := &engineStub{}
	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{exportedIndex{}}
	}), searchedBy(stub, indexedProduct{})...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	seed(t, client, &user)
	signed := client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
	stub.answer(nil, errors.New("down"))

	res := signed.PostJSON(exportsBase+"indexed/export?search=saw", asCSV)

	res.AssertStatus(http.StatusServiceUnavailable).
		AssertJSONPath("message", "The search service isn't answering, so the list can't be exported. Try again.")
}

func TestDirectIsChecked(t *testing.T) {
	t.Parallel()

	for _, direct := range []int{-1, 100_001} {
		err := start(nil, wheelhouse.New(func(cfg *settings) { cfg.Exports.Direct = direct }))
		if err == nil || !strings.Contains(err.Error(), "Config.Exports.Direct") {
			t.Errorf("%d: got %v", direct, err)
		}
	}
	for _, direct := range []int{0, 1, 100_000} {
		if err := start(nil, wheelhouse.New(func(cfg *settings) { cfg.Exports.Direct = direct })); err != nil {
			t.Errorf("%d: %v", direct, err)
		}
	}
}

type breakingProducts struct {
	resource.Base[testapp.Product]
	reads *atomic.Int32
}

// The second time the list is read, the query fails: that is the first part of
// a file, after the records to write were chosen.
func (p breakingProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: everyone, Export: everyone,
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			if p.reads.Add(1) == 2 {
				return q.WhereRaw("no_such_column = 1")
			}

			return q
		},
	}
}

func (breakingProducts) Table() []column.Column {
	return []column.Column{column.Text("name")}
}

// A file that is sent as it is written can end early and look whole: behind a
// proxy that speaks HTTP/1.0, or when the server stops. So it is written first.
func TestAnExportThatFailsPartWayIsNoFile(t *testing.T) {
	t.Parallel()

	reads := &atomic.Int32{}
	client := serve(t, func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{breakingProducts{reads: reads}}
	})
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	seed(t, client, &user)
	seed(t, client, goods("chair"))
	signed := client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")

	res := signed.PostJSON(exportsBase+"products/export", asCSV)

	res.AssertStatus(http.StatusInternalServerError)
	if got := res.Header.Get("Content-Disposition"); got != "" {
		t.Errorf("sent as a file: %q", got)
	}

	// A whole one says how long it is, so that a cut one is noticed.
	whole := signed.PostJSON(exportsBase+"products/export", asCSV).AssertOK()
	if got := whole.Header.Get("Content-Length"); got != strconv.Itoa(len(whole.Body)) {
		t.Errorf("length %q of %d bytes", got, len(whole.Body))
	}
}
