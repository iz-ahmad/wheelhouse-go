package testapp_test

import (
	"os"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestModelsRoundTripWithTheirRelations(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, nil)
	ctx := client.Context()

	user := testapp.User{Name: "Ana", Email: "ana@example.com", Password: "x"}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}
	post := testapp.Post{Title: "Hello", TeamID: 1, AuthorID: user.ID, Price: testapp.Money{Amount: 995, Currency: "EUR"}}
	if err := model.Create(ctx, &post); err != nil {
		t.Fatal(err)
	}
	tag := testapp.Tag{Name: "news"}
	if err := model.Create(ctx, &tag); err != nil {
		t.Fatal(err)
	}

	posts, err := model.Query[testapp.Post]().With("author", "tags").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0].Author == nil || posts[0].Author.Name != "Ana" || posts[0].Price.Amount != 995 {
		t.Fatalf("got %+v", posts)
	}

	users, err := model.Query[testapp.User]().With("posts").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || len(users[0].Posts) != 1 {
		t.Fatalf("got %+v", users)
	}
}

// CI names each job's database twice, by URL and by dialect, so a lost or
// mistyped URL can't pass quietly on SQLite.
func TestTheDatabaseIsTheOneAskedFor(t *testing.T) {
	t.Parallel()

	want := os.Getenv("WHEELHOUSE_TEST_DIALECT")
	if want == "" {
		t.Skip("WHEELHOUSE_TEST_DIALECT isn't set")
	}

	client := testapp.New(t, nil)

	if got := db.From(client.Context()).Dialect().String(); got != want {
		t.Fatalf("the tests run on %s, want %s: check WHEELHOUSE_TEST_DATABASE_URL", got, want)
	}
}
