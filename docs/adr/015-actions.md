# 015. Actions

Date: 2026-12-27

## Context

People need to do more with records than edit them: publish, refund, import. It has to work on one record, on a selection and on everything a list matches, without a queue, and without giving an action a way around the policy.

## What we measured

| Question | Result |
| --- | --- |
| 100 records in 100 transactions, each locked, changed and committed | 6 ms on SQLite, 19 ms on PostgreSQL, 47 ms on MySQL |
| Resuming by key, with `id > last` and the key as text | 120 number keys and 9 text keys each came once on SQLite, PostgreSQL and MySQL. The order differs between them but holds within one |

## Options

- **One kind of action for a row and another for a selection, or one.** Two would have the application write the loop, the locks and the report.
- **A selection as one transaction, or one per record.** One would roll back 213 good records for one bad one, and hold their locks until the end.
- **Many records in one long request, in a queue, or in parts.** A proxy cuts a long request off, and a queue needs a worker.
- **All that match: the browser sends the keys, or the tab, search and filters.** Keys for 10,000 records are a large request, and the server would have to check each against the list.

## Decision

- `action.Each` works on one record and `action.Page` on none. An `Each` action shows on the record, in its row and for a selection; `Single` keeps it off selections.
- A function takes `ctx`, not the request. It runs in a transaction, where the request's queries would run outside it, and a queue has no request.
- `Can` is required where the resource has a policy. With `AllowAll` and no policy, everyone in the panel may run it.
- Each record gets its own transaction: locked, in scope, `View`, `Can`, `When`, then the function.
- A selection reports what happened: done, skipped, refused with the reason. It isn't rolled back as a whole.
- An unexpected error stops the run and is reported once. A refusal doesn't.
- A request carries at most 100 records and starts none after 5 seconds. The client asks for the next part.
- All that match sends the tab, search and filters. The server applies them again under the scope, in key order, for at most 10,000 records.
- If the number that match isn't the number confirmed, nothing runs. A run never handles more than it.
- All that match isn't offered when the search service was down, and stops if it goes down.
- A result leads to a page of the panel or a path on this site.

### Queued runs

Added on 2026-12-30.

- With a queue that runs jobs later, all that match takes up to 100,000 records, and more than 10,000 run in a job. `Config.Actions.Queue` turns it off, `NoQueue` for one action.
- The job runs as the person, and asks their rights again as it goes. A `Scope` or tab that makes another query there ends it.
- A record's change and the run's place commit together, so no record is done twice.
- The run goes by key, up to the highest key that matched when it was asked for. Where keys aren't numbers, `created_at` bounds it too.
- An unexpected error fails that record and the run goes on; ten in a row end it.
- A run is a row of the panel's own, apart from exports: it has counts and refusals, and no file.

## Consequences

A large selection needs the page to stay open without a queue. A run that stops halfway leaves the earlier records done. A function that moves a record out of the scope isn't stopped, and its own queries aren't scoped: the guide says both.
