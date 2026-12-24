# 002. Assets, the Content Security Policy and the UI primitives

Date: 2026-12-23

## Context

The panel ships its interface inside the Go module, runs under a strict Content Security Policy, and needs dialogs, selects, menus and toasts that work with the keyboard and in right-to-left languages. Libraries for those inject styles and hide parts of the page, which a strict policy or an accessibility check may refuse.

## Decision

### Asset route

- `GET {path}/assets/{file...}` is registered with `app.Bare`: no session, cookies or CSRF work for a static file.
- File names hold a hash of their contents, so responses are `public, max-age=31536000, immutable`. There are no query strings, which some proxies don't key their caches on.
- Brotli (quality 11) and gzip (level 9) copies are made at build time and picked from `Accept-Encoding`, with `Vary` and a per-encoding `ETag`.
- Only the types the panel builds are served, each with a fixed `Content-Type` and `nosniff`. Source maps never are.
- A missing file is `no-store`, so a rolling deploy doesn't leave it cached as missing.

### Content Security Policy

Every page and API response the panel answers carries this, with a new nonce each time (a request the framework rejects first, such as a failed CSRF check, carries the framework's headers):

```
default-src 'none'; script-src 'nonce-{nonce}' 'strict-dynamic'; style-src 'self' 'nonce-{nonce}'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'; object-src 'none'
```

`unsafe-inline` and `unsafe-eval` are never added.

### UI primitives: Base UI

`@base-ui/react`, with `CSPProvider` given the page's nonce. A picker that searches is a button that opens a list with the search box inside it. A combobox whose input sits in the page isn't used until it passes (see below).

## Measurements

One page per library, served by the sample app under the policy above, driven with the keyboard in Chromium, Firefox and WebKit (Playwright 1.66.1, axe 4.14.1). The code is on the `spike/s2-primitives` branch (`ui/e2e/spike.spec.ts`).

| | Base UI 1.10.0 | Radix 1.9.1 | React Aria Components 1.23.0 |
| --- | --- | --- | --- |
| CSP violations | none | none | none |
| Keyboard: open, move, choose, Escape, focus returns | pass | pass | pass |
| Toast reached with | F6 | F8 | F6 |
| Right to left, 390 px wide: menu and popover open by their trigger, no sideways scroll | pass | pass | pass |
| axe `aria-hidden-focus` (serious) | combobox with its input in the page | Select, menu | combobox with its input in the page |
| Searchable select (search box inside the popup) | pass | no such component | pass |
| Added JavaScript, gzip | 79.5 kB | 44.9 kB | 80.6 kB |
| License | MIT | MIT | Apache-2.0 |

`aria-hidden-focus` reports that a popup marked the rest of the page `aria-hidden` while its controls could still take focus. Pressing Tab and Shift+Tab with a Select, menu, combobox or searchable select open never put the focus on a hidden element, in any library, so no user-facing fault was found. It still counts against a library: the panel's browser tests fail on any axe violation.

## How the choice was made

The rule: a library with a CSP violation, an axe violation or a broken keyboard path is out; among the rest the smallest wins, preferring Base UI within 5 kB.

- Radix is out: its Select and menu report the violation, and it has no combobox.
- Base UI and React Aria report it only for the combobox with its input in the page. Without that one pattern both pass everything, and they are within 5 kB, so Base UI.

## Consequences

- The panel has no type-ahead field whose input sits directly in a form, such as a tag input. If a form needs one, it has to pass axe first or this decision is revisited.
- Each new primitive is checked under the policy in the browser tests.
- Adding Base UI costs up to about 80 kB of gzip JavaScript for all seven components, loaded only by the screens that use them.
