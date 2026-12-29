# Large tables

Past some tens of thousands of rows, two things on a list get slow: counting every record that matches, and jumping far into numbered pages. Each resource chooses how it does both.

```go
func (History) Meta() resource.Meta {
	return resource.Meta{
		Slug:        "history",
		Total:       resource.CappedTotal,
		Paging:      resource.CursorPaging,
		DefaultSort: "-created_at",
	}
}
```

## What to choose

| Rows in the table | `Meta.Total` | `Meta.Paging` |
|---|---|---|
| Up to about 100,000 | `ExactTotal`, the default | `NumberedPaging`, the default |
| The exact number matters, and counting is slow | `CachedTotal` | `NumberedPaging` |
| More, where "10,000+" says enough | `CappedTotal` | `CursorPaging` |
| Even counting to 10,000 is slow, as with a heavy scope | `NoTotal` | `CursorPaging` |

On a million rows, an exact count took 40 to 80 ms, a count up to 10,000 took 2 to 17 ms, and a page far in took 15 to 40 ms by number and under 1 ms by cursor, in a list sorted by its key.

## Indexes

Neither choice helps a query the database has to scan for. Index the column a list is sorted by, followed by the key, and the columns its filters and tabs narrow by:

```text
t.Index("created_at", "id")
t.Index("kind", "created_at", "id")
```

[`wheelhouse:doctor`](commands.md#wheelhousedoctor) names what is missing on a table of over 10,000 rows, with the lines to add:

```text
warning  events: has over 10,000 rows and no index for sorting by duration_ms. Add to a migration: t.Index("duration_ms")
```

With `APP_DEBUG` on, the log says the same, once, the first time a list is sorted or filtered that way. The panel only reads your indexes; it never adds one.

It looks at the default sort, the sortable columns, and the `BelongsTo`, date range and number range filters. On PostgreSQL and MySQL it also asks for `deleted_at` where there is a trash. An index counts when the column comes first in it, or right after `deleted_at`, except on PostgreSQL, where such an index doesn't serve a sort. An index of only some rows, a full-text or hash index, and the part of an index from an expression or a column prefix on don't count.

It can ask for an index you don't need, and you can ignore it when:

- your policy's scope narrows every list by another column, such as a team, and your index starts with that one: the doctor doesn't see scopes;
- the table is written far more than it is read that way. You could also remove `Sortable()`, or the filter.

Two things it can't ask for:

- **SQLite and `deleted_at`.** Don't index `deleted_at` alone, or put it first in only some indexes. SQLite then reads every list through that index and sorts the whole table, until `ANALYZE` has run. If an index starts with `deleted_at`, give every column you sort by its own `(deleted_at, column)` index.
- **A column that can be empty, on PostgreSQL.** Lists put empty values first going up and last going down, which a plain index doesn't, so the doctor says nothing about sorting by it. Make the column one that can't be empty, or add the index yourself:

  ```sql
  create index posts_published_at on posts (published_at desc nulls last, id desc)
  ```

## Counts

`CappedTotal` counts no further than 10,000. The list, its tabs and the menu then read "10,000+".

`CachedTotal` keeps counts and totals for a minute, in the application's cache. Any write through the panel starts them all afresh, whichever table it is to. A write from anywhere else shows up to a minute late. Two people share a cached count only when their queries and values are the same, so a scope that binds the present time, such as `expires_at > now`, is counted every time. A time the database reads itself, as `now()` in `WhereRaw` does, leaves the query the same, and its count is kept like any other. Don't use it where the database itself decides who sees which rows, as with PostgreSQL's row-level security.

A column with totals still adds up every matching record, however the list counts them. On a very large table, leave them off or use `CachedTotal`.

## Cursor pages

A list with `CursorPaging` has Previous and Next, and no page numbers. It stays fast however far in, and rows that are added or deleted meanwhile don't make it show one twice or skip one.

The address holds the cursor, so a page can be reloaded or linked. It is encrypted and signed with `APP_KEY`, and only one the panel wrote is read. A new sort, filter, tab, search or page size starts at the first page, and so does a cursor that can't be read. A value too long for an address, as a long text can be, makes the cursor name its row instead. If that row is deleted or leaves the list meanwhile, the list starts at the first page again.

Only columns that can't be empty can be sorted. A derived list leaves the others unsortable. In a `Table` you write, `Sortable()` on a field that is a pointer or a `sql.Null` type stops startup. The panel goes by the field's type: where the database allows NULL in a column whose field can't hold it, as `t.Timestamps()` does, a row that holds NULL there fails its page. Make such a column NOT NULL before sorting by it. A `float32` column can't be sorted either, since it is rounded once it is read; use a `float64`.

With a [search engine](search.md), results come in the list's order rather than best match first.

## Selecting all that match

A run over everything a list matches takes at most 10,000 records. A list without a total counts them first, and one that matches more says to narrow it.
