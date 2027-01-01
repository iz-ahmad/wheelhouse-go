# Testing your panel

`wheelhousetest` checks what matters about a panel: who may open it, which records each user sees, and what they may change. It goes through the panel's API, so your policies, scopes and rules are the ones your users meet.

It works with the framework's test client. Import `github.com/iz-ahmad/wheelhouse-go/wheelhousetest` in your tests:

```go
wheelhousetest.As(t, client, &admin).
	AssertOpen().
	AssertMenu("products", "categories")
wheelhousetest.As(t, client, &member).AssertClosed()
wheelhousetest.AsGuest(t, client).AssertClosed()
```

`AssertMenu` wants exactly the resources you name, in the menu's order.

`As` and `AsGuest` start a new browser from the client you give them, so headers and cookies you set on it are not sent.

## Records

```go
products := wheelhousetest.As(t, client, &support).Resource("products")
products.AssertSees(mine.ID).AssertDoesNotSee(theirs.ID)
products.Create(wheelhousetest.Values{"name": "Lamp", "price": "49.90"}).AssertCreated()
products.Create(wheelhousetest.Values{"name": ""}).AssertInvalid("name")
products.Update(mine.ID, wheelhousetest.Values{"status": "live"}).AssertOK()
products.Delete(mine.ID).AssertForbidden()
```

`Edit` changes one value, as a cell of the list does:

```go
products.Edit(mine.ID, "stock", wheelhousetest.Values{"stock": 12}).AssertOK()
```

It takes the field and its inputs. An input you don't give, such as an amount's currency, keeps the record's value.

`AssertShows` checks what a record shows on [its own page](resources.md#a-page-to-read-a-record-on), written as a person reads it: a badge by its label, money with its currency, and an empty value as `""`:

```go
products.AssertShows(mine.ID, "price", "49.90 EUR")
```

`AssertTotal` checks a [total under the list](resources.md#totals-under-the-list):

```go
products.Filter("status", "live").AssertTotal("price", "sum", "49.90 EUR")
```

Money is written with its currency, several currencies in the order shown, as in `"9.95 EUR, 300 JPY"`, and a total of nothing is `""`.

`Tab` and `Filter` look at the list as it is on a tab, or narrowed by filters written as in its address:

```go
products.Tab("live").Filter("stock", "..5").AssertSees(mine.ID).AssertDoesNotSee(theirs.ID)
```

`Where` narrows it by an [advanced filter](resources.md#advanced-filter):

```go
products.Where(`{"any": [["stock", "between", "..5"], ["name", "starts", "Desk"]]}`).AssertSees(mine.ID)
```

Listing fails the test if the panel doesn't have the tab, leaves a filter value out, or refuses the advanced filter.

- `AssertSees` reads every page of the list.
- `AssertDoesNotSee` also checks that the record isn't found when it's read, saved or deleted. If a policy is wrong, it can change or delete that record, which a test database can take. On a tab or with filters it looks at the list alone.
- `Create` and `Update` send what the form would: the fields you don't name start at their defaults in a new record, and keep their values in a saved one.
- `Create`, `Update`, `Delete` and `Record` return the framework's response, so its assertions work.

A resource a user may not open:

```go
wheelhousetest.As(t, client, &support).Resource("users").AssertClosed()
```

## Actions

```go
products := wheelhousetest.As(t, client, &support).Resource("products")

products.AssertActions(draft.ID, "publish", "restock")
products.Act("restock", draft.ID, wheelhousetest.Values{"quantity": 3}).AssertOK()
products.Start("archive-sold-out", nil).AssertOK()

products.ActOn("publish", []any{draft.ID, live.ID}, nil).AssertDone(1).AssertSkipped(1)
products.Filter("status", "draft").ActOnAll("publish", nil).AssertDone(0)
```

- `Act` runs an [action](actions.md) on a record and `Start` one that runs on no record. Both return the framework's response.
- `AssertActions` wants exactly the actions the user may run on the record now.
- `ActOn` runs one on records as selecting them does, and `ActOnAll` on every record of the list, as its `Tab`, `Filter` and `Where` leave it. Both take `"delete"` too, and send every part of a long run. `ActOn` fails the test when given no records, so that "done on none" can't pass without asking the server.
- Over 10,000 records `ActOnAll` queues the run, as the panel does, and runs the worker's job in the test. It needs a queue that runs jobs later, such as `laraveltest.Queue("database")`, because a test's default is `sync`. A queued run lists its first 50 refusals, which is all `AssertRefused` sees.
- The result has `AssertDone`, `AssertSkipped`, for records the action didn't apply to or didn't find, and `AssertRefused`, for one that refused.

An action or an input the resource doesn't have fails the test with the closest name, because a refusal would look the same.

## The trash

For a resource with a [trash](resources.md#the-trash), `Delete` moves a record there, and `Restore` and `ForceDelete` act on one that is in it:

```go
products.Delete(mine.ID).AssertNoContent()
products.AssertTrashed(mine.ID).AssertDoesNotSee(mine.ID)
products.ForceDelete(mine.ID).AssertForbidden()
products.Restore(mine.ID).AssertNoContent()
products.AssertSees(mine.ID)
```

`AssertTrashed` wants each record in the trash, where the user can open it. `Tab("trash")` looks at the trash as the list shows it.

## Exports

`Export` takes the list away as the file would hold it, on the tab and with the filters and advanced filter asked for, and fails the test if the panel refuses. `AssertRows` wants these rows below the headings, in this order:

```go
products.Filter("status", "live").Export().
	AssertRows([]string{"Desk lamp", "live", "49.90", "EUR"})
```

See [Exports](exports.md) for how each value is written.

## Search everything

`Search` is what the user finds in the command palette, over every resource:

```go
wheelhousetest.As(t, client, &support).Search("lamp").
	AssertHas("products", "Desk lamp").
	AssertLacks("products", "Their lamp")
```

It fails the test if the text is blank or a resource couldn't be searched. `AssertLacks` also fails for a resource the palette never searches, and for one with more than the five matches it shows, since neither says anything. Search for something narrower in the second case.

## Values

A name the form doesn't have, or a read-only one, fails the test, because the panel would ignore it and the assertion after it could pass without it.

A form sends text, so give `Values` what you would type: `"49.90"` for an amount, `"2026-05-01"` for a date, a related record's ID for a picker. A date and time is `"2026-05-01T14:30:00Z"`. Booleans, integers, pointers to any of these, `fmt.Stringer` and `nil`, which empties the field, work too.
