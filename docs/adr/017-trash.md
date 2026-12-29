# 017. A trash for models with a deleted_at

Date: 2026-12-29

## Context

A model with a `deleted_at` column is meant to keep its rows, and the panel deleted them for good. Deleting should move such a record aside, show it in one place, and give it back.

## What we checked

| Question | Result |
| --- | --- |
| Soft deletes in Laravel Go 0.7.0 | None. A `deleted_at` is a column like any other, and `model.Delete` removes the row |
| Where a filter on `deleted_at` can't be forgotten | Every read of the panel starts at one query. A condition there comes before the policy's scope, so an `OrWhere` or a `Union` in a scope can't bring a row back |
| `model.Update` and `updated_at` | It moves `updated_at` unless the column is named. Naming its present value leaves it |
| Hooks on a move to the trash | `Updating` runs and `Updated` is sent. `Deleting` means the row goes |

## Options

- **Turn the trash on for each resource, or for each model with the column.** Asking would leave the surprise in place: a model that keeps its rows everywhere else loses them in the panel.
- **A page of its own, or a tab of the list.** A page would need its own search, filters and columns.
- **One `Delete` ability, or one for each operation.** Who may delete is often not who may delete for good.
- **Trash related records with their parent, or leave them.** Which ones should follow is the application's knowledge.

## Decision

- A nullable `time.Time` column `deleted_at` gives a trash. `Meta.NoTrash` turns it off.
- The condition is part of the source the panel reads from, not of each screen, and the trash is the same source reading the other rows. Only a label reads both, so that a record pointing into the trash still says what it points at.
- `Delete` moves to the trash. `Restore` and `ForceDelete` are new in the policy, both need `View`, and without one nobody may.
- Every trash operation finds its record in the trash, with a lock and within the scope. A record already restored isn't found, and a live one can't be deleted for good.
- Moving and restoring write through `model.Update`; deleting for good uses `model.Delete`.
- The trash is a last tab, for whoever may open the list, when the policy has one of the three. A record in it has its own read-only address, `/products/trash/12`; its old address stays "not found".
- Application actions don't run in the trash. After a move there the notice offers Undo to who may restore.

## Consequences

An application that relied on the panel removing rows with a `deleted_at` sets `Meta.NoTrash`. Its own queries read the trash, and its user provider signs in a trashed user, unless they say otherwise; the guide shows both, and the doctor warns about the second. A unique index counts trashed rows, and the form says so. The database's cascades don't run on a move, so related records stay. Nothing empties the trash by itself.
