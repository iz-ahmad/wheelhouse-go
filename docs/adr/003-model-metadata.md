# 003. Reading model metadata

Date: 2026-12-23

## Context

Lists and forms need a model's table, columns, key and relationships before any query runs. Laravel Go 0.5.0 exports `db.TableName`, `db.Fields`, `db.ColumnName` and `model.KeyField`, but nothing that describes relationships.

## Options

1. Read the SQL of a model's query (`ToSQL`). It needs a database connection, depends on each dialect's quoting, and says nothing about relationships.
2. Use the exported functions, and parse only the `model` tag ourselves.
3. Copy the framework's whole schema reader. It would drift.

## Decision

Option 2, in `internal/meta`. Framework panics become errors that name the type. Default keys are computed for `belongs_to`, `has_one` and `has_many`; the other kinds keep their tag options until something needs their keys.

Contract tests compare what `internal/meta` reports with what the framework does, on every supported database: the columns it selects, the columns that exist, every relationship it loads, and rows written using only the keys we computed.

## Consequences

- A change to the framework's naming rules fails the contract tests, and the nightly run.
- Relationship tags are parsed twice, by the framework and by us. An exported `model.Relations(reflect.Type)` would remove that; it's a candidate request upstream.
- Results are cached by type for the life of the process, since a type's description never changes.
