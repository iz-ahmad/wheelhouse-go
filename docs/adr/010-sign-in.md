# 010. Signing in

Date: 2026-12-26

## Context

A guest needs a way into the panel. The panel shares the application's session, so whatever signs a user into one signs them into the other. The application may already have a login page, with checks of its own.

## Options

- **Always the panel's own page.** It works everywhere, but a password on it would open an application whose own login asks for a second factor.
- **Only the application's page.** Nothing new to secure, but a new application has none, and the panel would be unusable until someone writes one.
- **The application's page when there is a route named `login`, else the panel's.** One setting forces the panel's.

## Decision

The third.

- The panel's page is HTML from the server with no script. It works before anything loads and costs the interface nothing.
- It checks the password with `auth.Validate`, asks `Config.CanAccess`, and only then calls `auth.LoginWithTwoFactor`, so a user with two-factor gets the application's challenge and not a session. `auth.Attempt` would sign in first, leaving a refused person signed in to the application.
- Because of that it counts attempts and dispatches the login events itself, with the framework's limiter, messages and event types.
- The page a guest asked for is kept under the panel's own session key, as a path of at most 512 bytes. The framework's key is private and may hold a page of the application's, and a long address overflows a cookie session. Only before a two-factor challenge is it also put under the framework's key, which the challenge page reads.

## Consequences

- Beside an application's `login` route, signing out answers with a page and a link, not a redirect: `form-action 'self'` blocks a form whose redirects leave the site.
- The panel keeps a copy of what `auth.Attempt` does, to be checked at each framework release.
- Behind a request guard the panel offers neither sign-in nor sign-out, even when the guard falls back to the session: whether it does isn't public.
- Setting two-factor up, password reset and the longer-term limits are still to come.
