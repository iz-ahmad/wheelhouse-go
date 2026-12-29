# Exports

A list, or a few records picked from it, can be taken away as an Excel or a CSV file. Nobody may until a policy says so.

## Say who may

`Export` is an ability of its own, asked together with `ViewAny`: reading a page of customers is not taking all of them home.

```go
type Shelves struct{ resource.Base[models.Category] }

func (Shelves) Policy() policy.Policy {
	return policy.For[models.User, models.Category]{
		ViewAny:    viewCategories,
		Export:     exportCategories,
		AllRecords: true,
	}
}
```

Those it allows get an **Export** button in the list's toolbar and in the selection bar. A resource with no policy, under `Config.AllowAll`, lets everyone who may open the panel export it.

## What is in the file

- From the toolbar: everything the list matches, on its tab, with its search and filters, not only the page on screen. From the selection bar: the records picked, or all that match.
- The columns showing, in the table's order. A column a person has hidden is left out.
- Only records within the policy's `Scope`, and in them only what the list shows: a column named like a secret is never there, and a related record outside its own scope is empty.
- In the list's order. A search is in the list's default order, not best match first.

A list of products is saved as `products-2026-12-29.xlsx` or `.csv`.

## Values

| In the list | In the file |
| --- | --- |
| Money | A number, with the point where the currency puts it. One currency for the column is in its heading, `Price (USD)`. Where each record has its own, a `Price currency` column follows |
| Date, and date with time | `2026-12-29`, and `2026-12-29T12:00:00Z` in UTC, with `(UTC)` in the heading |
| Yes or no | `true` or `false` |
| Badge | Its label |
| A column with `Display` | Its text |
| Long text | All of it. An Excel cell ends at 32,767 characters |

In an Excel file numbers, dates and true or false are typed, so they can be summed and sorted. A whole or decimal number of more than 15 digits, and a date before March 1900, is text: Excel would round or misread it. A floating point number is written to 15 digits.

A CSV file is UTF-8, with commas and CRLF line ends. Text that a spreadsheet would read as a formula, starting with `=`, `+`, `-`, `@`, a tab or a line break, gets an apostrophe in front, unless it is a plain number. A spreadsheet that separates at semicolons, as in much of Europe, also starts a cell inside a text, so one is added after a semicolon, a tab or a line break too: a list written as `- item` lines shows them. An Excel file marks such text as text and leaves it as it is.

## Limits

A file is written while the person waits, to a temporary file that is sent once it is whole and then removed. It holds up to 10,000 records. A list that matches more is refused with a message to narrow it. Raise or lower the limit, up to 100,000:

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.Exports.Direct = 50_000
})
```

Up to 100 records picked by hand can be exported at a time. Past that, filter the list to what you want, or select all that match.

With a search service, an export is refused while the service is down, rather than matched another way.

[Test](testing.md#exports) who gets which rows.
