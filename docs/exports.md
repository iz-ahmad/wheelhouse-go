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

A file is written while the person waits, to a temporary file that is sent once it is whole and then removed. It holds up to 10,000 records. A list that matches more is refused with a message to narrow it, unless [large lists are queued](#large-lists). Raise or lower the limit, up to 100,000:

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.Exports.Direct = 50_000
})
```

Up to 100 records picked by hand can be exported at a time. Past that, filter the list to what you want, or select all that match.

A person can start 10 exports a minute and 100 a day. The count is in your application's cache, and an export is refused when the cache can't count.

With a search service, an export is refused while the service is down, rather than matched another way.

## Large lists

With a queue worker, a list over the limit is written in the background instead, and downloaded from the panel's **Background tasks** page:

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.Exports.Queue = true
})
```

The person is told that the file is being prepared, and again when it is ready, on whichever page they are. A file holds up to 1,000,000 records.

### What it needs

- A queue that runs jobs later, such as `database`, with `queue.CreateTables` in a migration, or `redis`. With `sync` the file is written while the request waits, and with `discard` never. `wheelhouse:doctor` warns of both.
- A worker, `go run . queue:work` or `./app queue:work`, kept running.
- The [scheduler](https://go.laravel.com/docs/scheduling), which removes expired files every hour. Each new export removes some too.
- A private disk, the default one unless `Config.Exports.Disk` names another. A public disk is refused at startup. With several servers or workers, they need one disk between them, such as an S3 bucket, kept private. On S3, add a lifecycle rule that aborts incomplete multipart uploads, so that what a stopped worker left goes too.

### What a job can't see

A queued export runs as the person who asked for it, but not inside their request. Your `Scope`, tabs, filters and `Display` functions get the user with `auth.User`, the application's services and their language. They don't get the request: nothing a middleware put in the context, no route parameter, header or session.

The panel notes the query your `Scope` and tab make when an export is asked for. If they make another one in the job, the export is refused and the reason is in your error reports. So a `Scope` or tab that reads a request value gets no queued exports, and neither does one that binds a value that differs each time, such as a time written as text. Times bound as `time.Time` are left out of the comparison.

Still have such a `Scope` match nothing when the value isn't there, never everything:

```go
Scope: func(ctx context.Context, q *model.Builder[models.Product]) *model.Builder[models.Product] {
	team, ok := ctx.Value(teamKey{}).(int64)
	if !ok {
		return q.WhereRaw("1 = 0")
	}

	return q.WhereEq("team_id", team)
},
```

Read such a value from the user instead where you can, and it works in both places.

The user is read from the user model's table, not through your own `auth.Users` provider. If an ability needs something only your provider loads, a queued export is refused. One whose row is in the trash can't export.

### What is asked again

When the job runs, the person must still be able to open the panel and to export the resource, and the file holds what is in their scope at that moment. If a filter or the tab they used can't be applied as before, the export fails rather than holding more. A downloaded file is only ever given to the person who asked for it, and only while they may still export the resource.

### Limits for queued files

A person can have three exports waiting or running, and twenty kept. A file is removed after 24 hours. Change that with `Config.Exports.Keep`, from an hour to 30 days. A job has 30 minutes. One that fails says only that it couldn't be made; why is in your failed jobs and error reports.

Turning `Queue` off stops new ones. What people still have stays downloadable until it expires, but the scheduled clearing goes too.

[Test](testing.md#exports) who gets which rows.
