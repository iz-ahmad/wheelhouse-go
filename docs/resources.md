# Resources

A resource is one of your models that the panel manages.

wheelhouse-go is in development: a resource has a list, and pages to create, edit and delete its records. For what people can do besides that, see [actions.md](actions.md). For who may open the panel and how they sign in, see [sign-in.md](sign-in.md).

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

- The slug, label and icon: `Product` is `products`, "Products", with a package icon. The icon is guessed from common names ("orders" get a cart, "blog-posts" a page) and is a table for the rest. `Meta` sets your own.
- The sort order: newest first by `created_at`, or by the ID when there is none.
- The columns: the title (`name`, `title` or `email`, else the ID), then each `belongs_to` record's title, then the other columns in the struct's order, at most five between the title and `created_at`.

Keys, foreign keys, `updated_at`, `deleted_at`, long text such as `body` and `description`, and fields tagged `json:"-"` are left out.

The form has a field for every column the panel may write: the title first, then the struct's order. A `belongs_to` with a resource gets a picker. Columns that can't be null and have no default are required. A column that points at another record without such a relationship, such as `team_id`, is left out. Long text is a text area, and booleans, dates and choices sit beside the rest.

`AllowAll` lets everyone who may open the panel use resources that have no policy.

## Leave columns out, or pick them

`Except` and `Only` apply to the list and the form.

```go
return []resource.Resource{
	resource.Of[models.Product]().Except("stock", "category"),
	resource.Of[models.Category]().Only("name", "team_id"),
}
```

## Write a resource

Embed `resource.Base` and write any of `Meta`, `Table`, `Form` and `Policy`. Whatever you leave out is derived. [`wheelhouse:make-resource`](commands.md#wheelhousemake-resource) writes the type for you.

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
		column.DateTime("updated_at").HiddenByDefault(),
	}
}
```

A column is named by the database column, by a money struct's prefix (`price` for `price_amount` and `price_currency`), or by a relationship and a column of the related model (`category.name`, see [columns of related records](#columns-of-related-records)). The icons are listed in [`internal/icons/names.txt`](../internal/icons/names.txt).

## Columns

| Column | For |
| --- | --- |
| `column.Text` | Strings |
| `column.Number` | Integers and floats |
| `column.Decimal` | Amounts in whole units; add `Currency` for money |
| `column.Money` | A money struct, or an integer of minor units with `Currency` |
| `column.Badge` | A status or another short set of values, with `Tones` and `Labels` |
| `column.Boolean` | Yes or no |
| `column.Date`, `column.DateTime` | A day, or a moment in the reader's time zone; `Since` shows "3 days ago" |

Any column takes `Label`, `Help`, `Sortable`, `Display` and `HiddenByDefault`. `Searchable` is for text. A `Display` column is shown as the text your function returns.

A badge value without a label is shown as words: `out_of_stock` reads "Out of stock".

`column.Money` on an integer reads it as ISO 4217 minor units: cents for most currencies, whole yen, thousandths of a Kuwaiti dinar. Go's `number.Cents` shows the dinar in hundredths. If that is how you store amounts, add `Cents`: `column.Money("price").Cents()`.

## Columns of related records

A column may read a relationship: `category.name`, `profile.bio`, `latest_deployment.name`, `tags.name`. A `morph_to` is named alone, as `column.Text("subject")`, and shows the title of whatever it points at (see [relationships](relations.md#morph_to)).

- A relationship to one record (`belongs_to`, `has_one`, `morph_one`, `has_one_through`, and one of many) shows its value.
- A relationship to many names the first five, in key order, and counts the rest: "Go, Web, API, CLI, SQL +2 more". Only `column.Text` shows one.

Both show only what the related resource's policy lets the user see: a hidden record is neither named nor counted, and a record in the trash is left out. Every relationship but `belongs_to` needs a resource for its model. A `belongs_to` also works without one, and names a record in the trash, so that the value doesn't look lost. With one of many (`of_many`), the relationship picks the record, and a hidden pick shows as nothing rather than as the next best.

Such a column can't be sorted, searched or totalled, and only a `belongs_to` can be edited, on a record's page. Lists, records' pages and exports show it, and an export writes what the list does, so it too names five. A page takes the same number of queries for one row as for a hundred.

## Change the form

```go
func (Products) Form() layout.Node {
	return layout.Stack(
		layout.Grid(2,
			field.Text("name").Required().Max(120),
			field.BelongsTo("category"),
			field.Money("price").Currency("EUR", "USD"),
			field.Number("stock").Min(0),
		),
		field.Textarea("description").VisibleWhen(cond.Eq("status", models.Live)),
		layout.Side(
			field.Select("status").Default(models.Draft),
			field.Toggle("active"),
		),
	)
}
```

| Field | For |
| --- | --- |
| `field.Text`, `field.Textarea`, `field.Email` | Strings |
| `field.Number` | Integers and floats |
| `field.Decimal` | A `numeric.Decimal` |
| `field.Money` | A money struct, or an integer of minor units with one `Currency`. Where `Table` shows the column too, give both the same currency and `Cents` |
| `field.Select` | One of a set: `Options`, or the type's `Options` method |
| `field.Toggle` | A bool |
| `field.Date`, `field.DateTime` | A day, or a moment |
| `field.BelongsTo` | A `belongs_to` record, picked from those the user may see; its model needs a resource |
| `field.BelongsToMany` | The records of a many-to-many relationship |
| `field.MorphTo` | The record a `morph_to` points at: a type, then one of its records |

[Relationships](relations.md) has more on the last three, and on the tables of related records on a record's page.

Any field takes `Label`, `Help`, `Placeholder`, `Required`, `ReadOnly`, `OnlyOnCreate`, `Default`, `Rules` and `VisibleWhen`. Text, numbers and amounts take `Min` and `Max`, text takes `Regex`, and most take `Unique`.

When a record is saved, only what changed is checked and written, so an old value that today's rules refuse doesn't stop an edit to another field. A field that a change brings into view is checked, and your own `Rules` always run, since they may compare one field with another.

`layout.Stack` puts things one below another, `layout.Grid` in one to four columns, `layout.Section` under a heading, and `layout.Tabs` behind tabs made with `layout.Tab`. `layout.Side`, directly in the outermost stack, is the card beside the form.

`VisibleWhen` shows a field only while other fields hold certain values, using `cond.Eq`, `Ne`, `In`, `Gt`, `Gte`, `Lt`, `Lte`, `Empty`, `And`, `Or` and `Not`. A hidden field is neither checked nor saved. A condition's values have to be ones its field can have, such as one of a select's options.

A column the form doesn't offer may still need a value for a new record. If a column that isn't text, or that points at another record, such as `team_id`, is left out, can't be null and has no default, creating is off for that resource and the log says which. A derived form counts other text columns too. Offer the column, tag it `db:",default"`, or fill it in a `Creating` hook.

`Meta.Singular` names one record, as in "New product".

## Editing a record

The list links its first column to the record, and "New …" opens an empty form. A user without `Update` reads the record; `Delete` adds a button that asks first. When someone else saved the record in the meantime, changes to different fields are joined, and the user chooses where both changed the same one. Leaving a changed form asks, and a session that ends keeps the form until the same user signs in again.

What is typed is also kept in the browser's `localStorage` a second after the last change, and offered the next time the form opens: "Restore" or "Discard". A draft holds only the changed fields, what they held before, and the names of records picked in them. It is removed when the record is saved or deleted, and after a week. It isn't encrypted and signing out doesn't remove it, so set `Meta.NoDrafts` for forms that shouldn't stay on a device.

## A page to read a record on

A record opens on its form. Give the resource a `Detail` and it opens on a page to read it on instead, with the form behind an **Edit** button:

```go
func (Products) Detail() layout.Node {
	return layout.Stack(
		layout.Section("Product", layout.Grid(2,
			column.Text("name").Editable(),
			column.Text("category.name").Label("Category").Editable(),
			column.Money("price").Editable(),
			column.Text("description").Editable(),
		)),
		layout.Side(
			column.Badge("status").Editable(),
			column.DateTime("created_at").Since(),
		),
	)
}
```

`Detail` is laid out as a form is, with columns where a form has fields. A column shows its value as in a list, with long text on as many lines as it takes, and never a secret. `Sortable`, `Searchable`, `HiddenByDefault` and totals are for a list, and startup stops at them, as it does at a `Detail` without the policy's `View`.

`Editable` puts a pencil beside the value. It works for every field the form has: money with its currency, a relationship, a long text, a date. Save or Enter saves, with Ctrl or ⌘ in a long text, and pressing another pencil saves what was typed first. The field's rules apply, and a value someone else changed meanwhile is asked about, as [in a list](#editing-in-the-list). There is no pencil for someone who may not update the record, or while `VisibleWhen` hides the field.

The page is at `{path}/products/12` and the form at `{path}/products/12/edit`. An [action](actions.md) can send a person to either with `To`. [`AssertShows`](testing.md#records) checks what the page shows.

## The list

Search, sorting, the page and the page size are kept in the address, so a list can be linked and reloaded. A page holds 10, 25, 50 or 100 rows.

Search looks in the `Searchable` columns, ignores case and takes up to 100 characters. On SQLite, case is ignored only for ASCII letters. A resource can search with [Meilisearch or Typesense](search.md) instead. `Ctrl+K` searches [every resource at once](search.md#search-everything).

Rows can be ticked to delete them together, or to run an [action](actions.md#selections) on them. `Meta.NoBulkDelete` leaves deleting to one record at a time.

`Meta.Count` shows the number of records in the menu. `Meta.Total` chooses how the list, its tabs and the menu count, which matters on a large table:

| `Meta.Total` | What is counted |
|---|---|
| `resource.ExactTotal` | Every matching record, on every request. The default |
| `resource.CachedTotal` | The same, kept for a minute, as are the totals under the list. A write through the panel starts them afresh, and a write from elsewhere shows up to a minute late |
| `resource.CappedTotal` | Up to 10,000, and then it reads "10,000+" |
| `resource.NoTotal` | Nothing |

`Meta.Paging` chooses between page numbers and [cursor pages](large-tables.md#cursor-pages), which stay fast on a very large table. [Large tables](large-tables.md) says which to choose.

People share a cached count only when their queries and values are the same. Don't use `CachedTotal` where the database itself decides who sees which rows, as with PostgreSQL's row-level security or a `search_path` set per request: there the query is the same for everyone.

## Editing in the list

`Editable` lets a value be changed where the list shows it:

```go
func (Inventory) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable().Editable(),
		column.Badge("status").Editable(),
		column.Boolean("active").Editable(),
		column.Number("stock").Editable(),
	}
}
```

The form's field for the same column says how the value is edited and checked, with its label, options and rules. In a list it works for `field.Toggle`, `Select`, `Text`, `Email`, `Number` and `Decimal`; [a record's own page](#a-page-to-read-a-record-on) edits every kind. Startup stops when the form has no such field, the field is `ReadOnly`, `OnlyOnCreate` or of another kind, the column belongs to a relationship, or the policy has no `Update`. A derived table has no editable columns: write `Table` to have them.

A toggle is a switch that saves at once. Another cell opens an editor: Enter saves, Escape cancels, and leaving it with a changed value saves. A select saves as soon as something is chosen. A toggle that can be left unset is chosen from three like a select. A field that `VisibleWhen` hides for a record isn't edited in its row. An editable title stays a link to its record, with a pencil beside it.

An edit is a save of the form with one field changed, so the same `Update` ability, scope, rules and hooks apply. The value the person saw is sent along: if it was changed since, nothing is written, and they keep the new one or use theirs. Changes to the record's other fields don't matter. When a change needs something in another field, the cell says so and links to the form. A row that no longer matches the list leaves it, and a notice says so. A save refused after the person has moved on is said in a notice too.

## Totals under the list

`Sum`, `Avg`, `Min`, `Max` and `Count` put a total under a column:

```go
func (Takings) Table() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(),
		column.Money("price").Sum().Avg(),
		column.Number("stock").Sum(),
		column.DateTime("created_at").Min().Max(),
	}
}
```

A total is of every record the list matches, with its tab, filters and search, not only of the page shown, and never of a record outside the policy's scope. `Sum` and `Avg` are for numbers and money, `Min` and `Max` for dates too, and `Count`, how many records have a value, for any column of the model. A column of a relationship has no totals.

Money is added for each currency apart, the most used first, and ten currencies are shown. An average is rounded half away from zero: money to its smallest unit, other numbers to two decimal places, or to as many as the sum has if that is more.

Totals read every matching record again whenever the tab, filters or search change, and after records are changed: one query for all the columns, and one more for each money column that keeps its currency in a column. On a large table, index what you filter by, or leave totals out. Startup stops at a total on a resource with `NoTotal`. Totals are asked for only while a column that has them is shown.

## Filters

A list can be narrowed by the columns of its table, without any code:

| Column | Filter |
| --- | --- |
| A string or number type with an `Options` method, or a badge with `Labels` | One or more of its values |
| A bool | Yes or no |
| A column of a `belongs_to`, such as `category.name` | One or more related records, when that model has a resource. Its policy decides which are offered |
| A date, or a date and time | From one day to another |

A column with `Display` gets no filter, nor does a relationship that has such a column, because matching it would tell what the mask hides.

`Filters` chooses them yourself. It replaces the derived ones, and an empty list means none.

```go
func (Products) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status"),
		filter.BelongsTo("category"),
		filter.Boolean("active"),
		filter.NumberRange("stock"),
		filter.NumberRange("price").Currency("EUR"),
		filter.DateRange("created_at"),
	}
}
```

- A number range is never derived, so write the ones people need.
- Amounts are typed in whole units, so money needs its `Currency`. A money struct is matched in that currency only.
- A select of a plain string needs `Options`, and `Labels` names its values.
- A column the table doesn't show can be filtered, but a secret never can. One that starts hidden gets no filter of its own, so write it here if people need it. A field over a single-precision column needs the type `float32`, or a range can miss the number at its end.

In the panel, the Filters button beside the search opens them, in a sheet on a phone, and what is applied shows as chips. They stay in the list's address, so a link or a reload opens the same list. There a date range takes days, `created_at:2026-01-01..2026-01-31`, or `today`, `7d`, `30d` or `month`, which move with the calendar, and a day is the reader's.

In the API, each value is `filter=name:value`, repeated: `filter=status:live&filter=stock:..5`. A range has two ends, either of which may be empty. A date and time range takes two RFC 3339 times, and the second isn't included. A filter or a value the list doesn't know is left out, so that an old link still opens, and the response says what was used. A request carries at most 100 values of 200 characters.

A relationship filter matches only records its own resource shows the user, so it can't be used to find out what points at a hidden one.

## Advanced filter

A list also takes conditions in groups, where all of a group apply or any of them, such as chairs that have five reviews or more and are live or out of stock. There is nothing to write.

The Filters button opens it, under "Advanced filter". Each condition picks a field, a comparison and a value, and "Add group" puts conditions together with their own "all" or "any". Apply narrows the list, which shows one chip that says the conditions in words. The chip opens the builder again and its × clears it. It stays in the list's address, so a link, a reload or a saved view brings it back. A date is a day where the reader is, and "is in the last" counts back from today, so a saved view moves with the calendar. It applies beside the other filters: both have to hold.

The address and the API take it as `where`:

```json
{"all": [
  ["name", "contains", "chair"],
  ["reviews", "count", "5.."],
  {"any": [["status", "any_of", "live"], ["stock", "between", "..0"]]}
]}
```

A group is `{"all": […]}` or `{"any": […]}`, and holds conditions and other groups. A condition is a field, a comparison and its values, all as strings.

| Field | Comparisons | Values |
| --- | --- | --- |
| A string | `contains`, `lacks`, `starts`, `ends`, `is`, `is_not` | A text, matched without regard to case |
| A string or number with named values | `any_of`, `none_of` | One or more of them |
| A bool | `is` | `true` or `false` |
| A relationship with a resource, such as `category` | `any_of`, `none_of` | Keys of related records |
| A date, or a date and time | `between`, `outside` | `from..to`, as in a filter, either end open |
| A number, or money in its currency | `between`, `outside` | `from..to` |
| A has-one or has-many relationship with a resource, such as `reviews` | `count` | How many related records, as `n..m`, either end open |

The panel's address may also hold `["created_at", "last", "30"]`, which the panel turns into `between` before it asks. The API doesn't read `last`.

A field that can be without a value also takes `empty` and `filled`, with no values. A string is empty when it holds no value or `""`, and a relationship when it points at nothing the user can see.

The fields are the list's filters, then the columns of its table, hidden ones too, then those relationships. Left out are secrets, a column with `Display` that no filter in your `Filters()` names, because matching it would tell what the mask hides, a text column that holds a UUID, money whose currency is stored beside it unless a filter names one, and a relationship whose model has no resource or whose field is `json:"-"`. A field of a resource the user may not open isn't offered. A name is the filter's or the column's, and the resource's description in the API lists them with their comparisons.

- `lacks`, `is_not`, `none_of` and `outside` are the exact opposites, so they also match what has no value. An amount in another currency is outside every range.
- Related records are those the related resource's policy shows the user, without the trashed ones.
- A condition that can't be read refuses the whole filter, with a message, rather than being left out: an unknown field, comparison or value could otherwise show, export or delete more than was asked for. The same goes for a saved view that names a column or a value that is gone. A picked record that is gone, or that the user can't see, is left out of `any_of`, which only narrows, and refuses `none_of`, which would widen.
- It holds 20 conditions, groups 3 deep, 50 values in a condition, 200 characters in a value and 2,000 in all. A request with one counts as a search against the person's limit.

It narrows everything a filter does: the list, its totals, exports, and selecting all that match, also in a queued run. Tab counts ignore it, as they ignore filters. A text condition reads the table's rows as search does, and a `count` reads the related table, so index its foreign key. On a million rows with that index, a page under twenty conditions in three levels, three of them counts, took up to 2.5 s on SQLite and 1.8 s on PostgreSQL on a development machine. The slowest case is one that few rows match, which reads the whole table.

To leave a resource without it, set `NoAdvancedFilter` in its `Meta`.

## Tabs

`Tabs` splits a list into views of it. The first is the one the list opens on.

```go
func (Posts) Tabs() []tab.Tab {
	return []tab.Tab{
		tab.All(),
		tab.Where("mine", func(ctx context.Context, q *model.Builder[models.Post]) *model.Builder[models.Post] {
			return q.WhereEq("author_id", auth.User[models.User](ctx).ID)
		}),
		tab.Where("free", func(_ context.Context, q *model.Builder[models.Post]) *model.Builder[models.Post] {
			return q.WhereEq("price_amount", 0)
		}).Label("Free of charge").NoCount(),
	}
}
```

A tab's name is lowercase words with dashes, and is in the list's address. Its label comes from the name, or from `Label`. Each tab shows how many records it has among those the user may see, whatever the filters and search. `NoCount` leaves the number off a tab that is slow to count. Tabs are counted as `Meta.Total` says, and `NoTotal` counts none. A list has at most 12 tabs.

A tab is not a permission: it narrows what the policy's `Scope` allows and can't widen it, and anyone who may open the list may open every tab. Keep records from people with `Scope`.

## Saved views

The Views button keeps the list as it is under a name: its tab, filters, advanced filter, search, order and rows per page, but not its columns or the page number. The button shows a view's name while the list matches it, and the menu renames it, updates it to what is on screen, or deletes it.

A view is its owner's alone. A person keeps up to 50 of them on a resource, with names of up to 60 characters. Opening one is like opening a link to the list: the policy and its `Scope` apply as they always do, so a view never shows more than its owner may see.

## Choosing columns

The Columns button shows and hides the columns of the table, for one person on one resource. The first column, which leads to the record, is always shown. A column with `HiddenByDefault`, as `updated_at` above, starts hidden. Only what someone changed is kept, so a column you add later shows for everyone.

Hiding a column is not a permission: leave it out of `Table`. The panel sends every column of the table to everyone who may list the records.

Views and column choices are stored in the application's database, in `wheelhouse_views` and `wheelhouse_preferences`. An application that was [upgraded](installation.md#upgrading) without its migration still lists, but can't keep either.

## Say who may see what

A policy uses your application's own abilities.

```go
type Categories struct{ resource.Base[models.Category] }

func (Categories) Policy() policy.Policy {
	return policy.For[models.User, models.Category]{
		ViewAny: viewCategories,
		View:    viewCategory,
		Create:  createCategories,
		Update:  updateCategory,
		Delete:  deleteCategory,
		Scope: func(ctx context.Context, q *model.Builder[models.Category]) *model.Builder[models.Category] {
			return q.WhereEq("team_id", teamID(ctx))
		},
	}
}
```

- `ViewAny` decides who may open the list. Without it, nobody may.
- `View`, `Update` and `Delete` are asked about one record, and `Create` about a new one. Without an ability, nobody may. `Update` and `Delete` need `View`.
- `Scope` limits which records exist for the user. When everyone who may see the list sees every record, set `AllRecords: true` instead. A policy with neither stops startup.
- A `Scope`, and a tab's query, can't pick a database with `On`. The panel uses one database, the request's, for everything: every resource, the users and their sign-in, saved views and column choices. So one resource can't live on another database. To move the whole panel to a [named connection](https://go.laravel.com/docs/database#using-more-than-one-database), call `db.Connection` in a middleware of your application for every path of the panel, sign-in included, and run `laravel migrate --database=<name>` for it. `wheelhouse:doctor` and `wheelhouse:make-user` run no middleware and use the default database. To get past a replica's lag, use `db.Writer`.

No form offers `team_id`, so the `Category` model has to fill it in a `Creating` hook. Until it does, creating categories is off.

[Test](testing.md) what each user sees. A resource with no policy stops startup unless `AllowAll` is set. A resource's own policy always wins over `AllowAll`.

A policy's `Export` says who may take the list away as a file: see [Exports](exports.md).

## The trash

A model with a nullable `time.Time` column `deleted_at` has a trash, with nothing to turn on. Deleting a record then only fills in that column, and the list gets a last tab, **Trash**. The policy says who may take a record out again, or delete it for good:

```go
func (Notes) Policy() policy.Policy {
	return policy.For[models.User, models.Note]{
		ViewAny:     viewNotes,
		View:        viewNote,
		Delete:      editNote,
		Restore:     editNote,
		ForceDelete: purgeNote,
		AllRecords:  true,
	}
}
```

- `Delete` moves a record to the trash, `Restore` takes it out, and `ForceDelete` deletes it for good. Only a record in the trash can be deleted for good. `Restore` and `ForceDelete` need `View`, and without one of them nobody may. A resource with `AllowAll` and no policy lets everyone do all three.
- The tab is there when the policy has `Delete`, `Restore` or `ForceDelete`, for whoever may open the list, with the records their `Scope` lets them see. Search, filters, sorting, totals and saved views work in it. A record in the trash opens read-only at `{path}/notes/trash/12`.
- After a record is moved to the trash, the notice has **Undo** for who may restore it.
- Records in the trash can be selected to restore them or delete them for good together. `Meta.NoBulkDelete` leaves deleting to one at a time.

Everywhere else a record in the trash doesn't exist: not in lists, counts, totals, search, pickers, actions, edits or addresses. It is still named where another record points at it, so a product whose category is in the trash keeps showing its category, and saving the product keeps it.

What to know before turning a model's deletes into this:

- **Records that point at it stay.** Nothing is deleted, so the database's cascades don't run. To take children along, do it in the model's `Updating` hook, which receives `deleted_at`: the time, or nil on a restore.
- **A unique index counts the trash.** A form's `Unique` rule says when the value is taken by a record in the trash, to be restored or deleted for good first.
- **Hooks.** Moving to the trash and restoring change only `deleted_at`, through `model.Update`: `Updating` runs and `model.Updated` is sent, and `updated_at` stays. `Deleting` runs, and `model.Deleted` is sent, only when a record is deleted for good.
- **Your own queries still read the trash.** The panel leaves it out of its own reads. A `model.Query` in an action or anywhere else in your application has to say so, as does a relationship you load yourself:

```go
notes, err := model.Query[models.Note]().WhereNull("deleted_at").Get(ctx)
```

- **A search engine has to keep trashed records in its index,** because the trash is searched with it too.
- **A user model with a `deleted_at`** still signs in from the trash unless your user provider [refuses it](sign-in.md#users-in-the-trash).

If your policy's `Scope` already leaves trashed records out, with `WhereNull("deleted_at")`, take that out: the panel does it itself, and such a scope leaves the trash empty.

A resource with a trash keeps the names `trash` for a tab, and `restore` and `force-delete` for actions. Set `Meta.NoTrash` where `deleted_at` means something else: records are then deleted for good, and those with a `deleted_at` are listed like the rest.

## What is never shown

A column whose name says it holds a secret (a password, token, API key, PIN, one-time code and the like), and every `crypt.Encrypted` field, is never derived, and naming one in `Table`, `Form` or `Only` stops startup, as does a primary key with such a name. The check goes by names, so tag a secret with an unusual name `json:"-"` to keep it out of derived screens.

A related record's name, such as `category.name`, is shown by the rules of the first resource of its model. A model without a resource has no rules, so whoever sees the list sees the name.

## Name and color the panel

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.Brand = wheelhouse.Brand{
		Name:     "Acme",
		Accent:   "#7c3aed",
		Logo:     "/images/logo.svg",
		DarkLogo: "/images/logo-dark.svg",
		Favicon:  "/images/favicon.svg",
	}
})
```

Every field is optional. The name defaults to `WHEELHOUSE_BRAND`, then the application's, and the accent to indigo. The panel adjusts the accent's lightness in each theme so that text stays readable. Images are paths on your site.

## How long notices stay

After a record is saved, created or deleted, the panel says so in a notice that floats under the top bar and closes by itself after 4 seconds. The time doesn't run while the notice is pointed at or has keyboard focus. Change it, or keep notices open until they are closed:

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.Notices.Duration = 8 * time.Second // from 1 second to 1 hour
	cfg.Notices.KeepOpen = true            // or leave them until closed
})
```

A notice that asks you to do something, such as checking a record someone else changed, always stays.

## Keyboard

| Key | Does |
|---|---|
| `?` | Lists the shortcuts, and which of them work on the page |
| `/` | Goes to the list's search |
| `n` | New record, where one can be created |
| `e` | Edits the record on its page |
| `Ctrl+K`, `⌘K` | [Searches pages and records](search.md#search-everything) |
| `Ctrl+S`, `⌘S` | Saves the form |

The single keys do nothing while someone types or with a dialog or menu open. Each person can turn them off in the list `?` opens, which is also in the user menu as "Keyboard shortcuts".

## Translate the interface

The panel's text follows your application's locale. Translate it in your `lang/<locale>.json`, keyed by the English text, as you do your own:

```json
{ "Rows per page": "Lignes par page" }
```

The English texts are listed in [`internal/messages/en.json`](../internal/messages/en.json).

## Mistakes stop startup

An unknown column, relationship or icon, a column or field kind that doesn't fit the column's type, or a method with the wrong signature stops the application with every problem in one error:

```text
Config.Resources[0] (main.Products): Table: no column "nmae" on models.Product, did you mean "name"?
```
