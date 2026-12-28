# Your first resource

From an empty directory to a panel where each person writes and sees their own posts, with a test that proves it. It takes about ten minutes.

You need Go 1.27 or later and the [`laravel` command](https://go.laravel.com/docs/installation). wheelhouse-go is in development: there is no release yet.

## A new application

```sh
laravel new blog --go
cd blog
```

## Install the panel

```sh
go run github.com/iz-ahmad/wheelhouse-go/cmd/install@latest --sqlite
```

It lists every file it wants to create or change, and asks. Answer yes. `--sqlite` keeps the database in a file, so there is no database server to set up; leave it out to use PostgreSQL. You should see "Wheelhouse is installed."

[Installing](installation.md) says what each change is.

## Add a model

```sh
laravel make:migration create_posts_table
```

Fill in the migration it made in `database/migrations/`:

```go
// database/migrations/*_create_posts_table.go
package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPostsTable(ctx context.Context) error {
	return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Text("body")
		table.Boolean("published").Default(false)
		table.Timestamps()
	})
}
```

Then the model:

```go
// models/post.go
package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/auth"
)

type Post struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Published bool      `json:"published"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Creating gives a new post to whoever writes it.
func (p *Post) Creating(ctx context.Context) error {
	if p.UserID != 0 {
		return nil
	}
	// A seeder or a command has nobody signed in: it sets UserID itself.
	user := auth.User[User](ctx)
	if user == nil {
		return errors.New("a post needs a user: sign in, or set UserID")
	}
	p.UserID = user.ID

	return nil
}
```

`json:"-"` keeps `user_id` out of the panel and every response: nobody picks an author.

## Show it in the panel

Add `resource.Of[models.Post]()` to the panel's resources:

```go
// panel/panel.go
// Package panel sets up the admin panel.
package panel

import (
	"context"

	"go.laravel.com/auth"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

// Configure says who may use the panel and what it shows.
func Configure(cfg *wheelhouse.Config[models.User]) {
	cfg.CanAccess = func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsAdmin)
	}
	cfg.Grant = func(user *models.User) { user.IsAdmin = true }

	// Whoever may open the panel may do everything with a resource that has no
	// policy.
	cfg.AllowAll = true
	cfg.Resources = []resource.Resource{
		resource.Of[models.Post](),
		resource.Of[models.User](),
	}
}
```

## Open it

```sh
laravel migrate
laravel wheelhouse:make-user
laravel serve
```

`make-user` asks for a name, an email and a password. Leave `serve` running: it rebuilds the application when you change a file. Run the rest of the commands in a second terminal.

Open <http://localhost:8000/admin> and sign in. The menu has Posts and Users. Posts says "Nothing in Posts yet": press "New post", write one and save it. You should see "Post created."

## Change what it shows

The screens came from the model. To change them, have them written out:

```sh
laravel wheelhouse:make-resource Post --table --form
```

It writes `panel/posts.go`, and `Posts{}` takes the place of `resource.Of[models.Post]()` in `panel/panel.go`. Nothing looks different yet. Now name the `published` column "Live":

```go
// panel/posts.go
package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

// Posts is the panel's resource for models.Post.
type Posts struct{ resource.Base[models.Post] }

// Table is the resource's list.
func (Posts) Table() []column.Column {
	return []column.Column{
		column.Text("title").Sortable().Searchable(),
		column.Boolean("published").Label("Live").Sortable(),
		column.DateTime("created_at").Since().Sortable(),
	}
}

// Form is the resource's form.
func (Posts) Form() layout.Node {
	return layout.Stack(
		field.Text("title").Max(255).Required(),
		field.Textarea("body").Required(),
		layout.Side(
			field.Toggle("published"),
		),
	)
}
```

Reload the list: the column is now "Live". [Resources](resources.md) has every column and field, and how to give a record [a page to be read on](resources.md#a-page-to-read-a-record-on).

## Each person's own posts

So far everyone in the panel sees every post. A policy changes that:

```go
// panel/policy.go
package panel

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/policy"

	"app/models"
)

// Policy lets everyone in the panel write, and shows each of them only their
// own posts.
func (Posts) Policy() policy.Policy {
	return policy.For[models.User, models.Post]{
		ViewAny: anyone,
		View:    func(*models.Post) auth.Ability[models.User] { return anyone() },
		Create:  anyone,
		Update:  func(*models.Post) auth.Ability[models.User] { return anyone() },
		Delete:  func(*models.Post) auth.Ability[models.User] { return anyone() },
		Scope: func(ctx context.Context, q *model.Builder[models.Post]) *model.Builder[models.Post] {
			return q.WhereEq("user_id", models.CurrentUser(ctx).ID)
		},
	}
}

func anyone() auth.Ability[models.User] {
	return func(context.Context, *models.User) error { return nil }
}
```

`Scope` decides which posts exist for someone. The others aren't listed, and can't be read, saved or deleted by their address either.

Make a second account, then sign out and sign in with it:

```sh
laravel wheelhouse:make-user
```

Its Posts list is empty. Users has no policy yet, so everyone in the panel may edit every account: give it one before other people get in.

## Test it

```go
// tests/feature/posts_test.go
package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestEveryoneSeesOnlyTheirOwnPosts(t *testing.T) {
	client := tests.New(t)
	ana, ben := client.Create(factories.User), client.Create(factories.User)
	ana.IsAdmin = true

	theirs := models.Post{UserID: ben.ID, Title: "Ben's", Body: "Hello"}
	if err := model.Create(client.Context(), &theirs); err != nil {
		t.Fatal(err)
	}

	posts := wheelhousetest.As(t, client, &ana).Resource("posts")
	posts.Create(wheelhousetest.Values{"title": "Ana's", "body": "Hello"}).AssertCreated()
	posts.AssertDoesNotSee(theirs.ID)
}
```

```sh
go test ./...
```

The tests use their own database, so your posts stay. Take the `WhereEq` out of the scope and this test fails, which is the point of it. See [testing your panel](testing.md).

## Check it

```sh
laravel wheelhouse:doctor
```

It shows what the panel works out from your models, and warns about what looks wrong. Here it warns that users can't be created in the panel, because a password isn't a form field: `wheelhouse:make-user` creates them.

## Next

- [Resources](resources.md): columns, fields, layouts and policies.
- [Signing in](sign-in.md): who gets in, and how.
- [Commands](commands.md).
