# 018. Large tables

Date: 2026-12-29

## Context

A list counted every match on every request and paged by offset. At a million rows an exact count alone took 40 to 80 ms, over our budget of 50 ms for a page at the 95th percentile.

## Options

Counting:

- **The planner's estimate.** Free, but SQLite has none, and MySQL's was wrong by a factor of 7.
- **A counter table.** Exact and fast, but the panel would have to change the application's schema and see every write.
- **A capped count.** Never wrong, and its cost is bounded.
- **A cached count.** Exact when made, and as old as the cache allows.

Paging:

- **By offset.** Page numbers and any sort. A far page reads all before it.
- **By cursor.** The same cost at any depth, but no page numbers, and only columns that are never NULL can be sorted.

## Decision

- `Meta.Total` is exact by default, or cached for a minute, capped at 10,000, or none. There are no estimates.
- A cached count is kept under a hash of the statement, its values and the database connection, so it is shared only where the answer would be the same. Any write through the panel starts every count afresh, since a scope or a cascade can reach another table.
- `Meta.Paging` is numbered by default, or the framework's cursor pages, ordered by the sort column and then the key.
- A cursor is encrypted and signed, so no value from a request reaches the database through it. It also carries its sort, which the framework doesn't check, and one that doesn't fit reads the first page.
- A cursor whose values are too long for an address names its row instead.
- With cursor pages a column is sortable only if its field can't be empty and isn't a `float32`.
- Run over all that match, the panel first counts, no further than 10,000.

## Consequences

- A large table needs two lines in `Meta` and its indexes. The panel adds neither.
- A cached count can be a minute late after a write from outside the panel.
- Cursor pages can't jump to a page, and a search engine's results come in the list's order.
- A test that isn't run on pull requests measures a list of a million rows, on SQLite and PostgreSQL. A page takes 2 ms at the median and under 7 ms at the 95th percentile, first or 500,000 rows in, on the machine we measured on. The nightly workflow fails it over 50 ms.
