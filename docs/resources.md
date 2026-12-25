# Resources

A resource is one of your models that the panel manages.

wheelhouse-go is in development: resources are read and checked when your application starts, and the screens that show them aren't there yet.

## A model is enough

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.AllowAll = true
	cfg.Resources = []resource.Resource{
		resource.Of[models.Product](),
		resource.Of[models.Category](),
	}
})
```

The panel derives the rest from the model:

- The slug, label and icon: `Product` is `products`, "Products", with a table icon.
- The sort order: newest first by `created_at`, or by the ID when there is none.
- The columns: the title (`name`, `title` or `email`, else the ID), then each `belongs_to` record's title, then the other columns in the struct's order, at most five between the title and `created_at`.

Keys, foreign keys, `updated_at`, `deleted_at`, long text such as `body` and `description`, and fields tagged `json:"-"` are left out.

`AllowAll` lets everyone who may open the panel use resources that have no policy.

## Leave columns out, or pick them

```go
return []resource.Resource{
	resource.Of[models.Product]().Except("stock", "category"),
	resource.Of[models.Category]().Only("name", "team_id"),
}
```

## Write a resource

Embed `resource.Base` and write any of `Meta`, `Table` and `Policy`. Whatever you leave out is derived.

```go
type Products struct{ resource.Base[models.Product] }

func (Products) Meta() resource.Meta {
	return resource.Meta{Group: "Shop", Icon: "package", DefaultSort: "name"}
}

func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Text("category.name"),
		column.Badge("status").Tones(map[any]column.Tone{models.Live: column.Positive}),
		column.Money("price").Sortable(),
		column.DateTime("created_at").Since().Sortable(),
	}
}
```

A column is named by the database column, by a money struct's prefix (`price` for `price_amount` and `price_currency`), or by a `belongs_to` relationship and a column of it (`category.name`). The icons are listed in [`internal/icons/names.txt`](../internal/icons/names.txt).

## Say who may see what

A policy uses your application's own abilities.

```go
type Categories struct{ resource.Base[models.Category] }

func (Categories) Policy() policy.Policy {
	return policy.For[models.User, models.Category]{
		ViewAny: viewCategories,
		Scope: func(ctx context.Context, q *model.Builder[models.Category]) *model.Builder[models.Category] {
			return q.WhereEq("team_id", teamID(ctx))
		},
	}
}
```

- `ViewAny` decides who may open the list. Without it, nobody may.
- `Scope` limits which records exist for the user. When everyone who may see the list sees every record, set `AllRecords: true` instead. A policy with neither stops startup.

A resource with no policy stops startup unless `AllowAll` is set. A resource's own policy always wins over `AllowAll`.

## What is never shown

A column whose name says it holds a secret (a password, token, API key, PIN, one-time code and the like), and every `crypt.Encrypted` field, is never derived, and naming one in `Table` or `Only` stops startup, as does a primary key with such a name. The check goes by names, so tag a secret with an unusual name `json:"-"` to keep it out of derived screens.

A related record's name, such as `category.name`, is shown by the rules of the first resource of its model. A model without a resource has no rules, so whoever sees the list sees the name.

## Mistakes stop startup

An unknown column, relationship or icon, a column kind that doesn't fit the field's type, or a method with the wrong signature stops the application with every problem in one error:

```text
Config.Resources[0] (main.Products): Table: no column "nmae" on models.Product, did you mean "name"?
```
