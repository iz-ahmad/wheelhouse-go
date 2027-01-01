package wheelhouse_test

import (
	"context"
	"encoding/csv"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type fuzzedProducts struct{ resource.Base[testapp.Product] }

// A product with 100 or more in stock is nobody's.
func (fuzzedProducts) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Product]{
		ViewAny: everyone,
		View:    func(*testapp.Product) auth.Ability[testapp.User] { return everyone() },
		Export:  everyone,
		Scope: func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
			return q.Where("stock", "<", 100)
		},
	}
}

func (fuzzedProducts) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status"), filter.Boolean("active"), filter.BelongsTo("category"), filter.DateRange("created_at"),
		filter.DateRange("released_on"), filter.NumberRange("stock"), filter.NumberRange("weight"),
		filter.NumberRange("price").Currency("EUR"),
	}
}

func (fuzzedProducts) Tabs() []tab.Tab {
	return []tab.Tab{tab.All(), tab.Where("any", func(_ context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
		return q.Where("stock", ">", -1).OrWhereEq("active", true)
	})}
}

// totalledFuzz is the same products with totals under them.
type totalledFuzz struct{ fuzzedProducts }

func (totalledFuzz) Meta() resource.Meta { return resource.Meta{Slug: "totalled"} }

func (totalledFuzz) Table() []column.Column {
	return []column.Column{column.Text("name").Searchable(), column.Number("stock").Sum().Max()}
}

// indexedProduct is a product that a search engine keeps an index of.
type indexedProduct struct {
	model.Model
	ID    int64
	Name  string `search:"text"`
	Stock int64
}

func (indexedProduct) TableName() string { return "products" }

type indexedProducts struct{ resource.Base[indexedProduct] }

func (indexedProducts) Meta() resource.Meta {
	return resource.Meta{Slug: "indexed", EngineSearch: true}
}

func (indexedProducts) Policy() policy.Policy {
	return policy.For[testapp.User, indexedProduct]{
		ViewAny: everyone,
		View:    func(*indexedProduct) auth.Ability[testapp.User] { return everyone() },
		Export:  everyone,
		Scope: func(_ context.Context, q *model.Builder[indexedProduct]) *model.Builder[indexedProduct] {
			return q.Where("stock", "<", 100)
		},
	}
}

// current lets one client, made for the whole fuzz run, report to each run's t.
type current struct{ testing.TB }

// One user sends every input of a fuzz run, so a cache that counts nothing keeps
// the limits from answering instead of the panel.
func unlimited() laraveltest.Option {
	return laraveltest.Env(map[string]string{"CACHE_STORE": "discard"})
}

func FuzzListParameters(f *testing.F) {
	now := &current{TB: f}
	stub := &engineStub{}
	with := append(searchedBy(stub, indexedProduct{}), unlimited())
	client := testapp.New(now, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{fuzzedProducts{}, teamCategories{}, indexedProducts{}, totalledFuzz{}}
	}), with...)
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	mine := testapp.Category{TeamID: 1, Name: "Tools"}
	if err := model.Create(client.Context(), &user); err != nil {
		f.Fatal(err)
	}
	if err := model.Create(client.Context(), &mine); err != nil {
		f.Fatal(err)
	}
	var visible, every []string
	for _, stock := range []int64{1, 50, 100, 500} {
		product := goods("p")
		product.Stock, product.CategoryID, product.Active = stock, &mine.ID, true
		if err := model.Create(client.Context(), product); err != nil {
			f.Fatal(err)
		}
		every = append(every, strconv.FormatInt(product.ID, 10))
		if stock < 100 {
			visible = append(visible, strconv.FormatInt(product.ID, 10))
		}
	}
	// The engine knows nothing of the scope, and its index holds a deleted record.
	stub.answer(append(every, "999999"), nil)
	client = client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")

	for _, value := range []string{
		"status:live", "status:gone", "status", "status:", ":live", "active:false", "active:maybe", "category:1", "category:abc",
		"category:-1", "category:99999999999", "category:99999999999999999999", "created_at:2026-03-08T10:00:00Z..",
		"created_at:9999-12-31T23:00:00-02:00..", "released_on:2026-01-01..2026-01-31", "released_on:0999-01-01..",
		"released_on:..", "stock:4.5..", "stock:..99999999999", "stock:99999999999999999999..", "stock:NaN..",
		"weight:1.6..99999999999999999999999999999999999999.9", "price:10.001..19.999", "price:-99999999999999999..99999999999999999",
		"password:x", "stock:..\x00", "status:\xff", "stock:%27%20or%201=1..",
	} {
		f.Add("", "", "", value, "stock:..100", "1", "25", "")
	}
	f.Add("p%_", "-price", "any", "nope:1", "status:out_of_stock", "99999999999999999999", "7", "")
	f.Add("\x00\xff", "password", "nope", strings.Repeat("a", 500), "..", "-1", "1000000", "[")
	for _, where := range []string{
		`{"all":[["stock","between","..100"]]}`, `{"any":[["stock","between","100.."],{"all":[["name","contains","p"]]}]}`,
		`{"any":[["category","none_of","999999"]]}`, `{"all":[["password","is","x"]]}`, `{"all":[]}`,
	} {
		f.Add("", "", "", "", "", "1", "25", where)
	}

	f.Fuzz(func(t *testing.T, search, sort, chosen, one, two, page, perPage, where string) {
		now.TB = t
		query := url.Values{
			"search": {search}, "sort": {sort}, "tab": {chosen}, "filter": {one, two}, "page": {page}, "per_page": {perPage},
			"where": {where},
		}

		for _, slug := range []string{"products", "indexed"} {
			res := client.GetJSON("/admin/api/v1/resources/" + slug + "/records?" + query.Encode())

			switch res.Status {
			case http.StatusUnprocessableEntity:
			case http.StatusOK:
				for _, record := range decode[api.Records](t, res).Data {
					if !slices.Contains(visible, record.Key) {
						t.Fatalf("%q lists %s %s, outside the scope", query.Encode(), slug, record.Key)
					}
				}
			default:
				t.Fatalf("%q answers %d for %s: %s", query.Encode(), res.Status, slug, res.Body)
			}
		}

		for _, slug := range []string{"products", "indexed"} {
			res := client.PostJSON("/admin/api/v1/resources/"+slug+"/export?"+query.Encode(),
				map[string]any{"format": "csv", "columns": []string{"stock"}})

			switch res.Status {
			case http.StatusUnprocessableEntity:
			case http.StatusOK:
				rows, err := csv.NewReader(strings.NewReader(res.Body)).ReadAll()
				if err != nil {
					t.Fatalf("%q exports %s: %v: %s", query.Encode(), slug, err, res.Body)
				}
				// The two in scope hold 1 and 50.
				for _, row := range rows[1:] {
					if row[0] != "1" && row[0] != "50" {
						t.Fatalf("%q exports %s with %s in stock, outside the scope", query.Encode(), slug, row[0])
					}
				}
			default:
				t.Fatalf("%q answers %d for %s's export: %s", query.Encode(), res.Status, slug, res.Body)
			}
		}

		res := client.GetJSON("/admin/api/v1/resources/totalled/totals?" + query.Encode())
		switch res.Status {
		case http.StatusUnprocessableEntity:
		case http.StatusOK:
			// The two in scope hold 1 and 50.
			for _, total := range decode[api.Totals](t, res).Data["stock"] {
				if value := total.Values[0].Value; value != nil && *value != "1" && *value != "50" && *value != "51" {
					t.Fatalf("%q totals %s %s, from outside the scope", query.Encode(), total.Of, *value)
				}
			}
		default:
			t.Fatalf("%q answers %d for the totals: %s", query.Encode(), res.Status, res.Body)
		}
	})
}

// FuzzSelection sends what a run over every match is asked with.
func FuzzSelection(f *testing.F) {
	now := &current{TB: f}
	var seen []string
	var mu sync.Mutex
	client := testapp.New(now, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{fuzzedActions{seen: func(key string) {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, key)
		}}, teamCategories{}}
	}), unlimited())
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	if err := model.Create(client.Context(), &user); err != nil {
		f.Fatal(err)
	}
	var visible []string
	for _, stock := range []int64{1, 50, 100, 500} {
		product := goods("p")
		product.Stock, product.Active = stock, true
		if err := model.Create(client.Context(), product); err != nil {
			f.Fatal(err)
		}
		if stock < 100 {
			visible = append(visible, strconv.FormatInt(product.ID, 10))
		}
	}
	client = client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")

	f.Add("", "stock:..1000", "stock:1..", "", "any", 2, 2)
	f.Add("p%_", "active:true", "nope:1", "0", "nope", 4, 100)
	f.Add("\x00\xff", "stock:..\x00", "status", "-1", "", -1, -1)
	f.Add("' or 1=1 --", "stock:%27%20or%201=1..", "active:maybe", "99999999999999999999", "all", 10001, 1<<62)

	f.Fuzz(func(t *testing.T, search, one, two, after, chosen string, count, left int) {
		now.TB = t
		mu.Lock()
		seen = nil
		mu.Unlock()
		// A JSON body can't hold other bytes.
		for _, value := range []*string{&search, &one, &two, &after, &chosen} {
			*value = strings.ToValidUTF8(*value, "?")
		}
		asked := map[string]any{"search": search, "tab": chosen, "filter": []string{one, two}, "count": count, "left": left, "after": after}

		res := client.PostJSON("/admin/api/v1/resources/products/actions/note/selection", map[string]any{"_matching": asked})

		switch res.Status {
		case http.StatusOK, http.StatusUnprocessableEntity, http.StatusConflict:
		default:
			t.Fatalf("%v answers %d: %s", asked, res.Status, res.Body)
		}
		mu.Lock()
		defer mu.Unlock()
		for _, key := range seen {
			if !slices.Contains(visible, key) {
				t.Fatalf("%v ran on %s, outside the scope", asked, key)
			}
		}
	})
}

type fuzzedActions struct {
	fuzzedProducts
	seen func(key string)
}

func (a fuzzedActions) Actions() []action.Action {
	return []action.Action{action.Each("note", func(_ context.Context, p *testapp.Product, _ action.Input) (action.Result, error) {
		a.seen(strconv.FormatInt(p.ID, 10))

		return action.Result{}, nil
	}).Can(func(*testapp.Product) auth.Ability[testapp.User] { return everyone() })}
}

func FuzzEdit(f *testing.F) {
	now := &current{TB: f}
	client := testapp.New(now, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{formProducts{}, teamCategories{}}
	}), unlimited())
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	product := goods("Saw")
	if err := model.Create(client.Context(), &user); err != nil {
		f.Fatal(err)
	}
	if err := model.Create(client.Context(), product); err != nil {
		f.Fatal(err)
	}
	client = client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")
	path := "/admin/api/v1/resources/products/records/" + strconv.FormatInt(product.ID, 10)

	for _, body := range []string{
		`{"field":"name","values":{"name":"Axe"},"was":{"name":"Saw"}}`,
		`{"field":"price","values":{"price":"1.5","price_currency":"JPY"},"was":{"price":"19.99","price_currency":"EUR"}}`,
		`{"field":"category","values":{"category":"999"},"was":{"category":null}}`,
		`{"field":"stock","values":{"stock":"99999999999999999999"},"was":{"stock":"0"}}`,
		`{"field":"status","values":{"status":"live"},"was":{"status":"out_of_stock"}}`,
		`{"field":"name","values":{"name":"\u0000"},"was":{"name":"Saw"}}`,
		`{"field":"_version","values":{"_version":"x"},"was":{"_version":""}}`,
		`{"field":null,"values":null,"was":null}`,
		`[]`,
		`{`,
	} {
		f.Add(body)
	}

	f.Fuzz(func(t *testing.T, body string) {
		now.TB = t
		before, err := model.Query[testapp.Product]().Find(client.Context(), product.ID)
		if err != nil {
			t.Fatal(err)
		}

		res := client.PatchBody(path, "application/json", []byte(body))

		if res.Status >= http.StatusInternalServerError {
			t.Fatalf("%q answers %d: %s", body, res.Status, res.Body)
		}
		after, err := model.Query[testapp.Product]().Find(client.Context(), product.ID)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != http.StatusOK && !reflect.DeepEqual(before, after) {
			t.Fatalf("%q answers %d and wrote %+v", body, res.Status, after)
		}
	})
}
