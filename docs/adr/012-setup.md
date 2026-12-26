# 012. Setting up an application

Date: 2026-12-26

## Context

A developer with a new or existing application should get a working, closed panel with little typing, and keep code that reads like their own.

## Options

- **Who gets in: a list of emails in `.env`, or a column.** An email isn't proof of who someone is: where an application lets people change theirs unchecked, a user could take a listed address.
- **Installing: a command of the application, or a program of its own.** An application can't run a package's command before the package is registered.
- **Resources: write a file per model, or list the models.** Written files go stale when a model changes.
- **A file that can't be edited safely: skip it, or write nothing.** Half an installation is harder to fix than none.
- **Checking the database: read the migration status, or compare models with tables.** A package can't see the application's migrations.

## Decision

- The installer adds `IsAdmin bool` to the user model and a migration with default `false`. A boolean `IsAdmin` or `Admin` that exists is used instead.
- Installing is `go run github.com/iz-ahmad/wheelhouse-go/cmd/install`. There is no `wheelhouse:install`, and the skill file points at the docs inside the installed module, so nothing needs refreshing.
- It lists models with `resource.Of[…]()` and writes no resource files. `wheelhouse:make-resource` writes one when somebody wants to change something.
- All changes are worked out before the first is written. If one can't be made, none is, and the error shows the lines to add.
- `wheelhouse:doctor` compares each model with its table.

## Consequences

Only someone with access to the server makes an admin. The installer depends on the shape of a new application, and asks for the lines by hand where it differs. A missing table shows up as a missing column, not as a pending migration.
