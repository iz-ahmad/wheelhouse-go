//go:build integration

// These need Meilisearch and Typesense; see CONTRIBUTING.md.
package records_test

import (
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/search"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

type memo struct {
	model.Model
	ID            int64
	TeamID        int64
	AuthorID      int64
	Title         string  `search:"text,weight=3"`
	Body          *string `search:"text"`
	PriceAmount   int64
	PriceCurrency string
}

func (memo) TableName() string { return "posts" }

// onEngine is an application with an index of its own on a running service.
func onEngine(t *testing.T, engine string) *laraveltest.Client {
	t.Helper()

	key := map[string]string{"meilisearch": "MEILISEARCH_KEY", "typesense": "TYPESENSE_API_KEY"}[engine]
	if os.Getenv(key) == "" {
		t.Fatalf("%s is empty: start %s and set its key to run the integration tests", key, engine)
	}
	client := testapp.New(t, nil,
		laraveltest.Env(map[string]string{
			"SEARCH_ENGINE": engine,
			"SEARCH_PREFIX": "wheelhouse_test_" + uuid.New().String() + "_",
			key:             os.Getenv(key),
		}),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) { options.Searchable = []any{memo{}} }))
	return client
}

// drop deletes the test's index. Deferred, as a cleanup runs after the context ends.
func drop(client *laraveltest.Client) {
	client.Command("search:delete-index memo").AssertSuccessful()
}

func write(t *testing.T, client *laraveltest.Client, team int64, title, body string) {
	t.Helper()

	m := memo{TeamID: team, AuthorID: 1, Title: title, Body: &body, PriceCurrency: "USD"}
	if err := model.Create(client.Context(), &m); err != nil {
		t.Fatal(err)
	}
}

// titles is what team 1 finds, best match first.
func titles(t *testing.T, client *laraveltest.Client, engine, terms string) ([]string, int) {
	t.Helper()

	page, err := records.Of[memo]().List(client.Context(), records.Query{
		Scope:   func(query any) any { return query.(*model.Builder[memo]).WhereEq("team_id", 1) },
		Columns: []string{"title"}, Search: terms, SearchIn: []string{"title"}, Engine: engine, ByRank: true,
		Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Fallback {
		client.AssertNothingReported()
		t.Fatal("the engine didn't answer")
	}
	var out []string
	for _, record := range page.Records {
		out = append(out, record.(*memo).Title)
	}

	return out, *page.Total
}

// within tries until the index has caught up.
func within(t *testing.T, limit time.Duration, done func() bool) bool {
	t.Helper()

	for deadline := time.After(limit); ; {
		if done() {
			return true
		}
		select {
		case <-deadline:
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestTheRealEngines(t *testing.T) {
	t.Parallel()

	for _, engine := range []string{"meilisearch", "typesense"} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()

			client := onEngine(t, engine)
			defer drop(client)
			write(t, client, 1, "Carbonara", "pasta")
			write(t, client, 1, "Red chair", "")
			write(t, client, 1, "Red table", "walnut")
			write(t, client, 2, "Red chair", "")
			found := func(terms string, want ...string) {
				t.Helper()

				var got []string
				if !within(t, 10*time.Second, func() bool {
					got, _ = titles(t, client, engine, terms)

					return slices.Equal(got, want)
				}) {
					t.Errorf("%q: got %v, want %v", terms, got, want)
				}
			}

			found("carbonera", "Carbonara")
			found("red chair", "Red chair")
			found("walnut")

			write(t, client, 1, "Freshly written", "")
			if !within(t, 2*time.Second, func() bool {
				got, _ := titles(t, client, engine, "freshly")

				return len(got) == 1
			}) {
				t.Error("a new record isn't found within 2 seconds")
			}
		})
	}
}

// The doctor reads an index that answers an empty search with nothing as empty.
func TestAnIndexThatHoldsSomethingIsSeenAsSuch(t *testing.T) {
	t.Parallel()

	for _, engine := range []string{"meilisearch", "typesense"} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()

			client := onEngine(t, engine)
			defer drop(client)
			source := records.Of[memo]()
			client.Command("search:index").AssertSuccessful()

			if found, err := source.Indexed(client.Context()); found || err != nil {
				t.Fatalf("an empty index: got %v and %v", found, err)
			}
			write(t, client, 1, "Carbonara", "pasta")

			if !within(t, 10*time.Second, func() bool {
				found, err := source.Indexed(client.Context())

				return found && err == nil
			}) {
				t.Error("an index with a record is seen as empty")
			}
		})
	}
}

// Both engines return at most 1,000 keys here, and another team's can fill them.
func TestAFullAnswerFromARealEngine(t *testing.T) {
	t.Parallel()

	for _, engine := range []string{"meilisearch", "typesense"} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()

			client := onEngine(t, engine)
			defer drop(client)
			rows := make([]db.Values, 0, 1110)
			for i := range 1110 {
				team := int64(2)
				if i >= 1100 {
					team = 1
				}
				rows = append(rows, db.Values{"team_id": team, "author_id": 1, "title": "common " + strconv.Itoa(i), "price_amount": 0, "price_currency": "USD"})
			}
			for chunk := range slices.Chunk(rows, 200) {
				if err := db.Table("posts").Insert(client.Context(), chunk...); err != nil {
					t.Fatal(err)
				}
			}
			client.Command("search:import memo").AssertSuccessful()

			keys := 0
			if !within(t, 30*time.Second, func() bool {
				found, err := search.Query[memo]("common").Limit(1000).Keys(client.Context())
				keys = len(found)

				return err == nil && keys == 1000
			}) {
				t.Fatalf("the engine returned %d keys, want a full answer of 1000", keys)
			}

			if _, total := titles(t, client, engine, "common"); total != 10 {
				t.Errorf("got %d of the team's 10 records", total)
			}
		})
	}
}
