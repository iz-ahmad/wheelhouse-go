# 005. What is checked, and when

Date: 2026-12-23

## Context

A mistake in the panel's setup should show early and say how to fix it. A package can return an error from `Register`, but the application changes the middleware stacks after that, and route functions can't return an error.

## Options

- **Check everything in `Register`.** It can't see the final middleware stacks.
- **Panic while routes are built.** It stops the application, including its own pages, and reads like a crash.
- **Check settings in `Register`, check the stacks while routes are built, and close the panel if they're wrong.** The application's own routes keep working.

## Decision

The third. A check that can't fail startup fails closed: every panel route answers 500 and reports the reason.

| Check | Where it runs | What the developer sees |
| --- | --- | --- |
| Path and brand name | `Register` | `laravel.New` fails with every problem in one error |
| Resources: nil, slug, model, policy | `Register` | the same error |
| Screens: unknown columns, relationships and icons, column kinds that don't fit, secret columns, methods with the wrong signature | `Register` | the same error |
| A route the application already has under the panel's path | the framework, at startup | the framework's route conflict |
| The web group has `EncryptCookies`, `StartSession`, `ValidateCSRFToken` | web route function | panel routes answer 500; the log names the middleware and `bootstrap/app.go` |
| `ValidateCSRFToken.Except` doesn't match a panel write | each write request | 500; the log names the patterns |
| `CanAccess` is set | each request, signing in and out included | 403 notice page; with `APP_DEBUG` it says to set `Config.CanAccess` |
| Session driver, cache store, production settings | `wheelhouse:doctor` | a report, and exit status 1 for a problem |

## Consequences

- A wrong middleware setup is found on the first panel request, not at startup. `wheelhouse:doctor` runs the same checks.
- Without `StartSession` the framework's CSRF middleware already fails every web request, before the panel's own message.
