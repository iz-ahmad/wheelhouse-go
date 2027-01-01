# Changelog

This project follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [Semantic Versioning](https://semver.org/). Nothing has been released yet.

## [Unreleased]

### Added

- Relationships: tables of related records on a record's page, with New, Edit and Delete and, for a many-to-many, Attach and Detach with the join row's own values (`Relations` on a resource chooses them); `field.BelongsToMany` pickers; columns of related records for every kind; and `field.MorphTo`, a type and then a record. See `docs/relations.md`.
- An advanced filter for lists: conditions in all or any groups over a list's filters, the columns of its table and the number of related records, built in a dialog opened from the Filters button. It stays in the list's address and in saved views, and applies to lists, totals, exports and runs over all that match. The API takes it as `where`. `Meta.NoAdvancedFilter` leaves it out. `wheelhousetest` has `Where`. See `docs/resources.md`.
- Actions and deletes over up to 100,000 records, in your queue worker, when there are more than 10,000 and the queue runs jobs later: `Config.Actions.Queue`, on by default, and `NoQueue` on an action turns it off. A Background tasks page shows each run with its progress and refusals, and stops or removes it; `wheelhousetest`'s `ActOnAll` queues the same way. It needs a migration of the panel's (`laravel migrate`). `tasks` is now a reserved resource name. See `docs/actions.md`.
- Lists, and records picked from them, as Excel or CSV files, for those a policy's new `Export` ability allows, up to `Config.Exports.Direct` records (10,000). `wheelhousetest` has `Export` and `AssertRows`. See `docs/exports.md`.
- Queued exports, with `Config.Exports.Queue`: a list over the limit is written by your queue worker, up to 1,000,000 records, and downloaded from the Background tasks page for a day. It needs a migration of the panel's (`laravel migrate`). See `docs/exports.md`.
- Keyboard shortcuts: `?` lists them, `/` goes to the list's search, `n` creates, `e` edits, and `Ctrl+S` or `⌘S` saves the form. Each person can turn the single keys off. See `docs/resources.md`.
- Limits for each person: 10 exports a minute and 100 a day, 240 searches and 300 changes a minute. A run over many records waits out the limit and goes on.
- `wheelhouse:doctor` warns when a table of over 10,000 rows has no index for a sort, a filter or the trash its list uses, and with `APP_DEBUG` the log says so as lists are sorted and filtered. See `docs/large-tables.md`.
- `Meta.Paging: resource.CursorPaging` for very large tables: Previous and Next by cursor, as fast far in as on the first page, sorting only by columns that can't be empty. See `docs/large-tables.md`.
- `Meta.Total` for large tables: `CachedTotal` keeps counts and totals for a minute, and `CappedTotal` stops at 10,000. "Select all that match" also works with a capped total or none. See `docs/resources.md`.
- A trash for models with a `deleted_at`: a Trash tab, restoring and deleting for good by their own `Restore` and `ForceDelete` abilities, on one record or many, and Undo after deleting. `wheelhousetest` has `Restore`, `ForceDelete` and `AssertTrashed`, and `wheelhouse:doctor` warns when users have a trash. See `docs/resources.md`.
- A page to read a record on: `Detail()` on a resource lays out its columns, the record opens there with its form at `/edit`, and `Editable()` columns are changed by a pencil, whatever the field's kind. `wheelhousetest` has `AssertShows`. See `docs/resources.md`.
- Totals under a list: `Sum`, `Avg`, `Min`, `Max` and `Count` on a column, over every record the list matches, and for money per currency. `wheelhousetest` has `AssertTotal`. See `docs/resources.md`.
- Editing in a list: `Editable()` on a column lets its value be changed where it is shown, as a switch or in an editor, by the form's rules and never over a change the person didn't see. `wheelhousetest` has `Edit`. See `docs/resources.md`.
- Actions: `Actions` on a resource, with `action.Each` for a record and `action.Page` for none, their own `Can`, `When` and form, runs over selections and over all that match, and deleting a selection, which `Meta.NoBulkDelete` turns off. The panel offers them on a record's page, in each row's menu, for the rows selected in a list, in the list's header and in the command palette, which also opens the form for a new record. They run over the API and from `wheelhousetest` too. See `docs/actions.md`.
- Search with Meilisearch or Typesense for a resource with `Meta.EngineSearch`: typo-tolerant, best match first, always within the policy's scope, and the database's search when the service is down. `wheelhouse:doctor` checks the setup. See `docs/search.md`.
- A command palette, opened with `Ctrl+K`, `⌘K` or the top bar's Search button, which finds pages and the records of every resource the user may open. `Meta.NoGlobalSearch` leaves a resource out. See `docs/search.md`.
- `Search` on `wheelhousetest`, which checks what a user finds in the palette.
- Saved views: a list's tab, filters, search, order and page size, kept under a name for one person. A Columns button shows and hides columns, and `HiddenByDefault` starts one hidden. See `docs/resources.md`.
- Filters and tabs for lists: filters derived from a table's columns (none for a column with `Display`) or written with `filter`, tabs with `Tabs`, a count for each tab and a search for relationship filters. The panel shows a Filters button, chips for what is applied and the tabs, and keeps them in the list's address. See `docs/resources.md`.
- `Tab` and `Filter` on `wheelhousetest`'s resources. The kit also fails a test that sends a value the form would ignore, or names a resource the panel doesn't have.
- An installable package: `wheelhouse.New[U]()`.
- An installer, `go run github.com/iz-ahmad/wheelhouse-go/cmd/install`, which adds the panel to an application with an `is_admin` column, a `panel/panel.go` and a skill file for coding agents. See `docs/installation.md`.
- A tutorial, `docs/first-resource.md`, which CI follows in a new application.
- `wheelhousetest`, which tests who may open a panel, what each user sees and what they may change. See `docs/testing.md`.
- `wheelhouse:make-resource`, which writes a resource for a model, with its derived list and form to edit.
- `wheelhouse:make-user`, which creates a user for the panel or lets an existing one in through the new `Config.Grant`.
- `wheelhouse:doctor`, which reports missing tables and columns, a closed panel, unsafe production settings and what each derived screen shows. See `docs/commands.md`.
- Settings from `WHEELHOUSE_PATH` and `WHEELHOUSE_BRAND` or a configure function, checked at startup with every problem in one error.
- Resources (`resource.Resource`), checked against their models at startup.
- A panel closed by default: `Config.CanAccess` says who may open it.
- A strict Content Security Policy and other security headers on every page and API response.
- `GET {path}/api/v1/meta`, described in `internal/api/openapi.json`.
- The interface's assets, served by the panel from `{path}/assets/` with precompressed copies.
- A first interface: it loads under a strict Content Security Policy, asks the API who it is talking to, and follows the system's light or dark theme.
- A sample application in `examples/basic`, and browser tests of it in Chromium, Firefox and WebKit.
- Decision records in `docs/adr/`, including Base UI as the interface's primitives.
- The interface says so, with a way back, when the server is too slow or a script fails to load.
- Screens derived from a model (`resource.Of`), trimmed with `Except` and `Only`, or written with `Meta`, `Table` and `Policy`, and checked at startup. See `docs/resources.md`.
- List columns (`column`), and policies over the application's own abilities (`policy.For`).
- `column.Money(…).Cents()` for amounts stored as `number.Cents` reads them.
- Forms (`field`, `layout`, `cond`), written or derived from the model and checked at startup.
- `View`, `Create`, `Update` and `Delete` abilities on policies, and `resource.Meta`'s `Singular` and `NoDrafts`.
- The record API: a resource's form, reading, creating, saving and deleting a record, live validation, and the records a relationship may point at.
- The list API: a resource's columns and records, searched, sorted and paged within the policy's scope, with counts for the menu.
- The user's theme and sidebar choice, kept in a cookie.
- `Config.Brand` takes an accent color, logos and a favicon.
- The page knows the chosen theme and the text's direction, and the interface's text can be translated in the application's `lang` files.
- The panel's look: cards on a soft page, an indigo accent, the Inter typeface served by the panel itself, and short motion that stops for anyone who asks for less.
- Notices float over the page and close by themselves after 4 seconds. `Config.Notices` sets the time, or keeps them open.
- A resource's icon is guessed from its name, and a click anywhere on a row opens the record.
- The panel's screens: a sidebar with groups and counts, a drawer on small screens, a user menu with light, dark and system themes, and a list of each resource with search, sorting and paging.
- A size budget for the script the list and the form load, checked in CI.
- Pages to create, read, edit and delete records: errors by their fields and live checks, a picker for related records, conflicts with another person's save, a question before leaving, and a form that survives an ended session.
- Unsaved changes are kept in the browser for a week and offered when the form opens again, unless a resource sets `NoDrafts`.
- Signing in: the application's `login` route when it has one, else the panel's own page, forced with `Config.OwnSignIn`. Guests return to the page they asked for. See `docs/sign-in.md`.
- Signing out, from the user menu and from the page that refuses a signed-in user.
- An ended session offers signing in again, in a new tab when a form has unsaved changes.

### Changed

- `policy.Policy` has a new method, `MayExport`, so a policy written by hand rather than with `policy.For` has to add it.
- `Meta.SkipTotal` is replaced by `Meta.Total`: write `Total: resource.NoTotal` where you wrote `SkipTotal: true`. The counts in the panel's API are now `{count, more}`.
- A model with a nullable `deleted_at` is no longer deleted for good: the panel moves its records to a trash. Set `Meta.NoTrash` to delete them as before. A user model with a `deleted_at` needs its user provider to refuse the trash; see `docs/sign-in.md`. A policy `Scope` that filtered `deleted_at` itself leaves the trash empty, so take that condition out.
- Requires Laravel Go 0.7.0 or later. Read [its upgrade guide](https://github.com/laravel/go-framework/blob/v0.7.0/docs/upgrade.md) first, from 0.6.0 on: some default table names changed in 0.6.0, and decimals can no longer be compared with `==` since 0.7.0.
- Upgrading needs `laravel migrate`, for the panel's first tables: `wheelhouse_views` and `wheelhouse_preferences`.
- `resource.Resource` no longer asks for `Meta`: every method but the model is optional.
- `{path}/login` and `{path}/logout` are the panel's: an application with its own route there no longer starts. Move that route, or the panel with `WHEELHOUSE_PATH`.
- "Records can't be created" is logged on the first request to the panel, not by every command of the application.

### Security

- The panel's sign-in page asks a user who has two-factor sign-in for their code, and shows the session's `status` message, such as why a lapsed challenge sent them back.
- A resource without a policy stops startup unless `Config.AllowAll` is set.
- A sign-in login holding a control character is refused.
- Sign-in attempts are limited per login and network, and per network.
- Columns named like secrets, and encrypted ones, are never on a screen.
- Requires `golang.org/x/net` 0.64.0 or later, which fixes GO-2026-7051.
- A policy's `Scope` or a tab's query that picks a database with `On` is refused. Before, the list read the default database while a record was read from the other, and was saved and deleted in the default one. The panel uses one database, the request's, for everything: see "Say who may see what" in `docs/resources.md`.
