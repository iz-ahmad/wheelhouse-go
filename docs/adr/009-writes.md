# 009. Writing records

Date: 2026-12-25

## Context

Create, edit and delete have to stay inside the policy, keep other people's changes, and behave the same on SQLite, PostgreSQL, MySQL and MariaDB. `model.Update` has no version condition, `updated_at` can be missing or coarse, and SQLite has no row locks.

## Options

- Compare `updated_at`: cheap, but useless without the column, and two saves in one second look alike.
- A version column: exact, but every application has to add it, and writes from outside the panel don't move it.
- A hash of the form's columns: needs no schema change and only counts what the form could overwrite.

## Decision

- A record's version is a SHA-256 over the columns its form shows. A save sends it back as `_version`.
- An update compares it twice: before the rules, so that a changed record is reported as changed, and inside the transaction on the row it locked. A difference answers 409 with the record as it is now.
- The transaction reads the row with `FOR UPDATE` as its first statement, so that MySQL and MariaDB see the latest row. SQLite has no row locks and runs one writer at a time.
- After a create or an update the record has to be in the policy's scope still, and an updated one has to be viewable. Otherwise the transaction is rolled back with 403.
- `model.Create` replaces a zero value in a `db:",default"` column with the database's default. The panel writes those zero values with a second statement in the same transaction.
- A transaction is tried three times when the database reports a deadlock or a like conflict.
- What the database refuses (a unique or foreign key, a check, a value it can't store) answers 422 in the panel's words.

## Consequences

- A new record with such a zero value fires `Updating` and `Updated` as well as `Creating` and `Created`, and its hooks see the default first.
- A change to a column the form doesn't show isn't a conflict, and isn't overwritten either.
- Hooks and events of the model run for every write. Listeners run after the commit.
