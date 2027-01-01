# Actions

An action is something people do with a resource's records besides editing them: publish a product, refund an order, import prices.

## Write one

A resource has the actions its `Actions` method returns:

```go
func (Products) Actions() []action.Action {
	return []action.Action{
		action.Each("publish", publish).Can(editor).When(isDraft),
		action.Each("restock", restock).Single().Can(editor).
			Form(field.Number("quantity").Label("How many arrived").Required().Min(1)),
		action.Page("mark-sold-out", markSoldOut).Danger().Can(editors).
			Confirm("Every product with none in stock will be marked out of stock."),
	}
}

func publish(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	return action.Result{}, model.Update(ctx, p, db.Values{"status": models.Live})
}
```

There are two kinds:

| Made with | Runs on | Offered |
| --- | --- | --- |
| `action.Each` | One record at a time, inside a transaction that has it locked | On the record, in its row and for a selection |
| `action.Page` | No record | On the list |

`Single` keeps an `Each` action off selections. Both kinds take `Label`, `Icon`, `Form`, `Danger`, which marks what can't be taken back, and `Confirm`, which sets the question to ask first. A name is lowercase words with dashes, and `delete` is the panel's own. A resource has at most 20 actions.

Use the `ctx` your function is given for every call. It carries the user and the record's transaction.

## Where people find it

| Kind | In the panel |
| --- | --- |
| `Each` | On the record's page, in its row's menu in the list, and for the rows selected there |
| `Page` | In the list's header, and in the command palette under Actions |

A page with one action shows it as a button, and with more as an "Actions" menu. An action with a form, a `Confirm` text or `Danger` asks in a dialog first; any other runs as soon as it is chosen. The dialog shows the form's errors, or why the action refused, and keeps what was typed. A row's menu also deletes, for someone who may.

## Who may run it

`Can` says who. A resource with a policy needs it on each action, or the application doesn't start. With `Config.AllowAll` and no policy, anyone who may open the panel may run an action without one.

```go
func editor(*models.Product) auth.Ability[models.User] { return editors() }

func editors() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error { return auth.Allow(user.IsAdmin) }
}
```

`When` says which records an action applies to:

```go
func isDraft(p *models.Product) bool { return p.Status == models.Draft }
```

For every run, the server finds the record within the policy's `Scope`, asks `View`, `Can` and `When`, and checks the input. Then it opens the transaction, locks the record and asks again before your function runs.

That is what makes a second run harmless: after a double click, or two people pressing the same button, the second finds that the action no longer applies. An action without `When` can run twice.

## Ask for input

`Form` takes the same fields and layouts as a record's [form](resources.md#change-the-form), at most 20 fields:

```go
func restock(ctx context.Context, p *models.Product, in action.Input) (action.Result, error) {
	arrived, err := in.Get[int64]("quantity")
	if err != nil {
		return action.Result{}, err
	}

	return action.Result{}, model.Update(ctx, p, db.Values{"stock": p.Stock + arrived})
}
```

`Get` returns the field as its type, and the zero value when it was left empty. `Has` tells the two apart.

| Field | `Get` with |
| --- | --- |
| `field.Text`, `field.Textarea`, `field.Email` | `string` |
| `field.Number` | `int64` |
| `field.Decimal` | `numeric.Decimal` |
| `field.Toggle` | `bool` |
| `field.Date` | `date.Date` |
| `field.DateTime` | `time.Time` |
| `field.Select` | The type of its options |
| `field.BelongsTo` | The type of the foreign key |

A `BelongsTo` names one of the model's relationships, and offers and takes only the records its policy shows. `Unique`, `ReadOnly`, `OnlyOnCreate` and `field.Money` belong to a record's form and can't be used here.

To test a function by itself, make its input with `action.NewInput`.

## Answer

An `action.Result` says what to show and where to go:

```go
func unpublish(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	if p.Stock > 0 {
		return action.Result{}, action.Refuse("It still has stock to sell.")
	}

	return action.Result{Message: "Back to draft.", To: "products"}, model.Update(ctx, p, db.Values{"status": models.Draft})
}
```

- An empty `Message` says that the action is done, such as "Publish: done."
- `To` is a page of the panel, such as `products/12`, or `products/12/edit` for the record's form, or a path on this site, such as `/invoices/3`. Anything else is an error.
- `action.Refuse` is an answer to the person, who reads it, translated when the application has the words.
- What the database refuses, such as a name that is taken, is said in the panel's words.
- An error that carries a 4xx status, as many of the framework's do, shows its message and isn't reported.
- Any other error is reported, and the person sees nothing of it.

An error of any kind rolls the record's transaction back. A page action has no transaction: open one with `db.Transaction` where its writes belong together.

## Mail and other outside work

A deadlock runs your function again, and an error rolls its writes back, but neither can take back a sent mail. Hold such work until the transaction commits:

```go
func announce(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	if err := model.Update(ctx, p, db.Values{"status": models.Live}); err != nil {
		return action.Result{}, err
	}

	return action.Result{}, db.AfterCommit(ctx, func(ctx context.Context) error {
		return mailArrival(ctx, p.ID)
	})
}
```

If it fails then, the change stays and the error is reported.

## Selections

An `Each` action without `Single` runs on many records at once. People tick rows in the list, across pages, and Shift+click takes a range. With the whole page ticked, "Select all" takes everything the list matches, and on a list without a total it counts them first. A bar then floats at the bottom with the actions and, where the policy lets people delete, Delete. The selection ends when the tab, search or filters change.

Each record gets its own transaction and the same checks, so one that refuses doesn't stop the rest. Who may run an action is asked record by record: the bar offers it, and the records someone may not run it on are listed as refused.

A run over many records shows the number before it asks, then how far it is, with a button to stop it after the part in hand. When every record was done, a notice says how many. Otherwise a dialog says how many were done, didn't apply or were gone, and names each refusal with its reason. Refused records stay selected, so they can be put right. A run over many records doesn't use the result's `Message` or `To`.

A run in the page goes in parts of at most 100 records, and a part starts no new record after 5 seconds. Nothing carries on once the page is closed, and leaving it asks first. What was done stays done, however a run ends:

- **Stopped:** someone stopped it, a function returned an unexpected error, or the server refused a later part. The rest weren't changed.
- **Lost:** a part got no answer, so up to 100 more records may have been done. The panel never sends a part again. It offers to reload the list.

At most 1,000 records can be ticked by hand, and a run over all that match takes at most 10,000 in the page, or 100,000 [in the background](#in-the-background). All that match is the tab, search and filters, applied again on the server within the policy's scope. If there are no longer as many as the person confirmed, nothing runs and they are asked again. It works whatever `Meta.Total` says: without an exact total the panel counts first, no further than 10,000, or 100,000 with a queue. It isn't offered while the search service is down.

Deleting a selection is built in where the policy lets people delete. `Meta.NoBulkDelete` removes it.

### In the background

With a queue that runs jobs later, a run over all that match may take up to 100,000 records, and one over 10,000 is done by your queue worker. It goes on with the page closed. This covers `Each` actions without `Single`, and deleting, restoring and deleting for good.

The person is told when it ends, on whatever page of the panel they are. The **Background tasks** page shows each run's progress, what it did and the first 50 refusals with their reasons, and stops or removes it. It also says when a run hasn't started or has stopped moving, which usually means no worker is running. An action that isn't queued can't be chosen while more than 10,000 are selected.

It needs `QUEUE_CONNECTION` set to `database`, with `queue.CreateTables` in a migration, or `redis`, a worker that is kept running (`go run . queue:work` or `./app queue:work`), and the panel's migration (`laravel migrate`). With `sync` or `discard` runs stay in the page, at most 10,000. `wheelhouse:doctor` warns of a missing `jobs` table.

It is on by default. `cfg.Actions.Queue = false` turns it off, and `NoQueue` keeps one action in the page:

```go
action.Each("publish", publish).NoQueue().Can(editor),
```

A queued run does each record as the page does: in its own transaction, locked, within the scope, after asking `View`, `Can` and `When`. A record's change and the run's place are saved together, so a run that a worker left half done goes on where it was and does no record twice, even by an action without `When`.

A queued run keeps the tab, search and filters, not a list of records, and applies them again as it goes. It takes no record made since it was asked for, and never more than the person confirmed. One that stops matching before the run reaches it is left alone, and an older one that starts to match may be taken in its place. Restoring and deleting for good take nothing thrown away since the question. If the list comes to make another query, because a filter can no longer be applied or the `Scope` answers differently, the run stops within 500 records and says so.

A long run works in turns of about two minutes and queues each next one, so other jobs go in between.

Mail, calls to other services and other outside work belong in `db.AfterCommit`: a record whose change is undone then sends nothing.

The job runs as the person who asked, but not inside their request: [what a job can't see](exports.md#what-a-job-cant-see) holds here too. A `Scope` or tab that makes another query in the job ends the run before its first record. The form's values are stored until the run ends, and must read back from JSON as they were written. An action whose input doesn't needs `NoQueue`.

A refusal is noted and the run goes on. So does a run past an unexpected error, which is reported: ten records failing in a row end it. Stopping a run, or losing the right to do it, ends it at the record it is on. What was done stays done.

A person can have three runs waiting or running, and twenty kept. A report is kept for 7 days.

## Your own queries aren't scoped

The panel finds the record within the policy's `Scope`. What your function reads or writes itself is not scoped: `model.Query` sees every row. Narrow it yourself:

```go
func clearSoldOut(ctx context.Context, _ action.Input) (action.Result, error) {
	_, err := model.Query[models.Category]().
		WhereEq("team_id", teamID(ctx)).
		WhereEq("name", "Sold out").
		Delete(ctx)

	return action.Result{}, err
}
```

A write on a query like this one runs no model hooks or events.

The panel also doesn't check that a record is still in scope after your function changed it. If moving it to another team mustn't be possible, refuse it in the function.

## Test it

[`wheelhousetest`](testing.md#actions) runs actions as a user would, through the same checks:

```go
products := wheelhousetest.As(t, client, &editor).Resource("products")
products.AssertActions(draft.ID, "publish", "restock")
products.Act("restock", draft.ID, wheelhousetest.Values{"quantity": 3}).AssertOK()
products.Start("mark-sold-out", nil).AssertOK()
products.ActOn("publish", []any{draft.ID, theirs.ID}, nil).AssertDone(1).AssertSkipped(1)
products.Filter("status", "draft").ActOnAll("publish", nil).AssertDone(0)
```

A record outside the user's scope is skipped. For your own queries, run the action and then check that another team's records are as they were.
