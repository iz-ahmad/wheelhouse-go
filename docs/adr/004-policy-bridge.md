# 004. Who may open the panel

Date: 2026-12-23

## Context

The panel has to ask the application who may do what, inside a request and, later, inside queued jobs (exports, bulk actions). The application's `User` type is its own. The framework already has abilities (`auth.Ability[U]`) and policies built from them.

## Options

- **The framework's ability type, with the panel generic over `U`.** Type-safe, and policies work unchanged. `U` appears in `New`, `Config` and, later, in resource builders.
- **An interface on the user model** (`CanAccessPanel() bool`). No generics, but it can't depend on a context, can't fail, and isn't how the framework authorizes.
- **A panel-specific permission type.** A second authorization system to keep in step with the first.

## Decision

`Config.CanAccess` is an `auth.Ability[U]`, and the panel is `Panel[U]`. The gate calls `auth.Authorize`. A nil ability closes the panel to everyone.

M1's per-resource policies use the same type. A job asks them with `auth.WithUser`, and `gate_test.go` shows the same ability answering outside a request.

Which records a list shows is not an ability. It is a separate, explicit `Scope` on the resource: an ability answers yes or no for one thing, and filtering rows after loading them would leak counts and break pagination.

## Consequences

- An application's policies work in the panel without adapters.
- A `*auth.Denial` becomes the notice page with the denial's status. `auth.DenyAsNotFound` becomes the framework's plain 404, so a hidden panel doesn't announce itself.
- Any other error from an ability is answered as the framework answers that error (a model that isn't found is a 404, most others a reported 500), and is never an open door.
- A guest is asked to sign in before the ability is asked, so `DenyAsNotFound` hides the panel from signed-in users only. Signing in on the panel's page asks the ability before the user is signed in ([010](010-sign-in.md)).
- **`U` must be the only user type the application signs in by session.** The session holds a user's ID and no type, so a second type's sign-in would open the panel as the `U` with that ID. The panel closes when the web group has a session guard for another type. A guard on a route group can't be seen from the panel.
