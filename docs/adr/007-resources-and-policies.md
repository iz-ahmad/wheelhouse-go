# 007. Resources and policies

Date: 2026-12-24

## Context

A resource should take one line when the model says enough, and grow without being rewritten when it doesn't. It must not show a record or a column by accident.

## Options

Naming columns:

- **Strings** (`column.Text("title")`), checked at startup. Short and readable, but a typo is found when the application starts, not when it compiles.
- **Field pointers or generated code.** Found by the compiler, at the price of noise in every line or a step to run after each model change.

Saying who may see what:

- **A struct of the application's ability functions** (`policy.For`). Each one sits under its operation's name and the compiler checks its type.
- **A constructor that takes abilities in order.** It can't tell which is which.
- **A scope derived from per-record abilities.** Filtering after loading leaks counts and breaks pagination.

## Decision

- Strings, with every mistake reported at startup, with the closest name.
- Screens derived from the model. `Meta`, `Table` and `Policy` each replace one part, and are optional.
- `policy.For[User, Model]` with `ViewAny` and a required `Scope`, or `AllRecords: true`. A bool, not a ready-made `Scope` function: passing a generic function there crashes the Go 1.27.5 compiler.
- A resource without a policy is an error unless `Config.AllowAll` says otherwise.
- Only `internal/records` starts a query, and it refuses to without a scope. A test keeps other packages from using `model` or `db` to read.

## Consequences

- A renamed column is found at startup, so an application's tests should start it.
- Opening a panel without policies takes one explicit line.
- New reads go through `internal/records`, which is also where tenancy will go.
- A method with the wrong signature compiles, so startup has to check for it.
- Secret columns are recognized by name. An unusual name needs `json:"-"`.
