# 013. Filters, tabs, saved views and columns

Date: 2026-12-26

## Context

People need to narrow a long list, come back to the same list later, and see the columns they work with. A filter is request text that ends up in a query, and anything remembered for a person has to stay theirs.

## Options

- **Filters in the address: a parameter per filter, one JSON value, or one repeated parameter.** A parameter per filter collides with `page` and `sort` and can't be typed in the API description. JSON isn't readable in a link.
- **A filter the list doesn't know: refuse the request, or leave it out.** Refusing breaks every old link and saved view once a resource changes.
- **A day in a date filter: the server's, the panel's, or the reader's.** The list already shows times in the reader's time zone.
- **Views and column choices: in the browser, in a cookie, or in the database.** A browser forgets them and another device never has them. A cookie is too small.
- **Hiding a column: in the server's answer, or in the browser.** Leaving it out of the answer would look like a permission without being one.

## Decision

- One parameter, repeated: `filter=status:live&filter=created_at:7d`. Names are matched against the list's own filters, and values are converted to the column's type and bound.
- A filter, value or tab the list doesn't know is left out, and the response says what was used. The panel shows only that.
- Days are the reader's. The browser turns a day into two moments, and the server takes moments only.
- Views and column choices are in the panel's own tables, `wheelhouse_views` and `wheelhouse_preferences`, keyed by the user and the resource. Lists work without them.
- A view is a saved address: tab, filters, search, order and rows per page. Column choices are kept as differences from the resource's default. The API sends every column, and the browser hides some.

## Consequences

Upgrading needs `laravel migrate`. A link or a view never claims a filter that isn't applied, but may show more than it once did after a filter is removed, so anything that acts on many records at once has to refuse what it doesn't know instead. The server needs no time zone database. A column added later shows for everyone. Hiding a column keeps nothing from anyone.
