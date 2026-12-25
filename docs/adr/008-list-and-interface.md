# 008. The list and the interface

Date: 2026-12-24

## Context

The first screen is a list. It has to stay inside the policy's scope, hold up on large tables and all four databases, keep money and large numbers exact, and load quickly. What it is showing has to survive a reload and the Back button.

## Options

Paging:

- **By offset.** Page numbers work and any sort does. Far pages get slower.
- **By cursor.** Fast at any depth, but no page numbers, and every sort needs a unique, indexed order.

Values:

- **JSON numbers and dates.** The browser reads them as floating point, which loses digits in large numbers.
- **Strings**, with the column saying what kind they are.

The theme and sidebar choices:

- **In the browser's storage.** The server can't write the theme into the page, so it flashes.
- **In the database.** Needs a table and a migration in every application.
- **In a cookie.**

Libraries: a router that reads and writes the query string, a cache for server data that can cancel a request, and one icon set. None may inject styles without the nonce.

## Decision

- One query path, in `internal/records`, for rows, totals and counts.
- Offset paging with a total. `Meta.SkipTotal` leaves the count out for large tables.
- Values travel as strings or null. The browser formats them without converting money or large numbers to floating point.
- A currency's decimals come from our ISO 4217 list, not from the browser, which gives cash digits for some currencies.
- An encrypted, `HttpOnly` cookie holds the theme and sidebar choice.
- `wouter` for routing, `@tanstack/react-query` for server data, `lucide-react` for icons, importing only those we list.
- The list screen loads 150,196 bytes of script, gzipped. CI fails above 154,877: the first measurement, 149,877, plus 5 kB.

## Consequences

- A list's page, size, sort and search are in its address, so it can be shared and reloaded.
- Cursor paging and approximate counts are left for M2.
- A new browser loses the theme choice until M4 moves it to the database.
- The list is already just past 150 kB. Before the next screen we load parts such as the drawer and menus on demand, or move the line.
