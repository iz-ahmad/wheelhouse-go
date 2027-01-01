package wheelhousetest_test

import (
	"context"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

type Posts struct{ resource.Base[testapp.Post] }

func (Posts) Form() layout.Node {
	return layout.Stack(field.Text("title").Required(), field.Number("team_id").Required(), field.BelongsTo("author").Required(), field.BelongsToMany("tags"), field.Money("price").Currency("EUR"))
}

func TestAManyToManyIsSetByItsKeys(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[testapp.User]) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.Resources = []resource.Resource{Posts{}, Tags{}, resource.Of[testapp.User]()}
		cfg.AllowAll = true
	}), laraveltest.Env(map[string]string{"DATABASE_URL": testapp.DatabaseURL()}))
	admin := testapp.User{Name: "Admin", Email: "admin@example.com", IsAdmin: true}
	if err := model.Create(client.Context(), &admin); err != nil {
		t.Fatal(err)
	}
	made := func(name string) int64 {
		tag := testapp.Tag{Name: name}
		if err := model.Create(client.Context(), &tag); err != nil {
			t.Fatal(err)
		}

		return tag.ID
	}
	first, second := made("first"), made("second")
	posts := wheelhousetest.As(t, client, &admin).Resource("posts")
	linked := func(want ...int64) {
		t.Helper()
		post, err := model.Query[testapp.Post]().With("tags").Latest("id").First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, tag := range post.Tags {
			got = append(got, tag.ID)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("linked %v, want %v", got, want)
		}
	}

	posts.Create(wheelhousetest.Values{"title": "one", "team_id": 1, "price": "1.00", "author": admin.ID, "tags": []int64{first, second}}).AssertCreated()
	linked(first, second)
	post, err := model.Query[testapp.Post]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Left out, the links stay.
	posts.Update(post.ID, wheelhousetest.Values{"title": "two"}).AssertOK()
	linked(first, second)
	posts.Update(post.ID, wheelhousetest.Values{"tags": []any{second}}).AssertOK()
	linked(second)
	posts.Update(post.ID, wheelhousetest.Values{"tags": []int64{}}).AssertOK()
	linked()
}
