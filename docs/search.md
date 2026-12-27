# Search

The search box on a list looks in the `Searchable` columns. Out of the box it asks your database for text that contains what was typed, which needs no setup and suits most tables.

Use a search engine when people should find a record despite a typo, or when tables are large enough that the database is slow at it. wheelhouse-go works with [Meilisearch](https://www.meilisearch.com) and [Typesense](https://typesense.org) through Laravel Go's model search.

## Set up the engine

Run the service, then name it in `.env`. For Meilisearch:

```ini
SEARCH_ENGINE=meilisearch
MEILISEARCH_HOST=http://127.0.0.1:7700
MEILISEARCH_KEY=your-key
```

For Typesense:

```ini
SEARCH_ENGINE=typesense
TYPESENSE_HOST=127.0.0.1
TYPESENSE_PORT=8108
TYPESENSE_PROTOCOL=http
TYPESENSE_API_KEY=your-key
```

`SEARCH_PREFIX` keeps applications that share a service apart. Laravel Go's search guide describes the rest, such as queued syncing.

## Make a resource use it

A resource opts in. Three things have to agree.

**The model** tags the field of every `Searchable` column with `text`, `prefix` or `fulltext`:

```go
type Article struct {
	model.Model
	ID       int64
	AuthorID int64
	Title    string  `search:"text,weight=3"`
	Body     *string `search:"text"`
}
```

**The application** lists the model in `bootstrap/app.go`:

```go
return laravel.Options{
	Searchable: []any{Article{}},
}
```

**The resource** says `EngineSearch`:

```go
type Articles struct{ resource.Base[Article] }

func (Articles) Meta() resource.Meta {
	return resource.Meta{EngineSearch: true}
}

func (Articles) Table() []column.Column {
	return []column.Column{
		column.Text("title").Searchable().Sortable(),
		column.Text("body").Searchable(),
	}
}
```

Then create the index and fill it:

```sh
laravel search:index
laravel search:import Article
```

Run both again after you add a `Searchable` column or a search tag. Until then the service doesn't know the column: Meilisearch refuses every search, and Typesense finds nothing.

`laravel wheelhouse:doctor` says if the model isn't listed, if the service doesn't answer, or if the index is empty.

A missing tag stops the application, whatever `SEARCH_ENGINE` says, so it doesn't first show in production. With `SEARCH_ENGINE` set to `database`, or unset, the list searches the database as before. Another engine, such as `turbopuffer`, stops startup.

## What is searched

- Only the `Searchable` columns, even when the model tags more fields.
- Every word has to match. An engine matches whole words and the start of words, not any run of letters. When it finds nothing at all, the database's text match is used, so `onara` still finds "Carbonara".
- An engine may not return every match when very many different words start the same way.
- The engine is only asked which keys match. Your policy's `Scope`, the tab and the filters then decide what is shown and counted, as for any list. Nothing else the engine holds reaches the panel.
- The best match comes first until someone sorts by a column.
- An engine answers with at most 1,000 keys. When a search matches that many, the list keeps its own order and also finds what the database's text match finds, so a record the user may see isn't lost behind records they may not.
- The pickers for a relationship, in forms and filters, search the database.

A model with a `SearchDocument` method can't use `EngineSearch`: its index holds the document's fields, not the model's columns. A `Searchable` column can't be the model's key.

A model with a `SearchIndexed` method keeps some records out of its index. The panel finds those only when there are 1,000 matches or the engine is down.

## Keep the index current

What the panel writes is synced, as is anything saved with `model.Create`, `model.Update` or `model.Delete`. A bulk write on a query skips model events, so sync what it changed:

```go
func retitle(ctx context.Context, author int64, title string) error {
	if _, err := db.Table("articles").WhereEq("author_id", author).Update(ctx, db.Values{"title": title}); err != nil {
		return err
	}

	return search.Sync(ctx, model.Query[Article]().WhereEq("author_id", author))
}
```

A record that was deleted and is still in the index is never shown or counted. A change that isn't synced yet is found under its old text, and under its new text only when the engine finds nothing else.

## Search everything

`Ctrl+K`, `⌘K` on a Mac, or the Search button in the top bar opens the panel's palette. It finds pages by name as you type, and records in every resource the user may open. It works with the database and with an engine, and needs no setup.

A resource's records are searched when:

- its table has a `Searchable` column of the model's own,
- its policy, if it has one, has a `View` ability, so that a result has a page to open,
- and `Meta.NoGlobalSearch` isn't set.

Each shows its first 5 matches, and a link to its list with the same search when there are more. The link opens the list on its `tab.All()`. A list with tabs but none of those opens on its first, so the link says "Search in" and not "See all in". A result is named by the model's name, title or email, or its key without one, beside the first other `Searchable` column.

To leave a resource out:

```go
func (Archive) Meta() resource.Meta {
	return resource.Meta{NoGlobalSearch: true}
}
```

The palette follows the list's rules: `ViewAny` and `Scope` decide what is found. `View` isn't asked for each result, so a record inside `Scope` that `View` refuses is listed and then refused when opened. Keep records from people with `Scope`.

A search takes up to 100 characters, and each user can make 120 a minute. It has 3 seconds in all: a resource that fails or hasn't answered by then is named under the results, and the others still show. Failures and timeouts are reported.

## When the engine is down

The list waits 2 seconds, then searches the database instead and says so: "The search service didn’t answer, so these are plain text matches." The error goes to your application's error reporter and is never shown to the user.
