# Security

wheelhouse-go is in development and has no released version, so don't run it in production.

## Reporting a vulnerability

Report it privately through [GitHub security advisories](https://github.com/iz-ahmad/wheelhouse-go/security/advisories/new). Don't open a public issue. You'll get a reply, and a published advisory once a fix is out.

## Secure defaults and their tests

Every secure default is listed here with the test that proves it.

| Default | Test |
| --- | --- |
| Nobody opens the panel until `Config.CanAccess` says who may | `TestAPanelWithoutCanAccessIsClosedToEveryone` |
| A guest is refused, on pages and on the API | `TestAGuestIsAskedToSignIn` |
| An ability that fails is a server error, never access | `TestAnAbilityThatFailsIsAServerError` |
| Every page and API response the panel answers has a strict Content Security Policy with its own nonce, and can't be framed (requests the framework rejects first, such as a failed CSRF check, carry the framework's headers) | `TestCanAccessDecidesWhoOpensThePanel`, `TestEveryResponseHasItsOwnNonce` |
| Panel pages and API responses are never cached (`no-store`) | `TestCanAccessDecidesWhoOpensThePanel` |
| Writes from another site are refused (CSRF) | `TestAWriteFromAnotherSiteIsRefused` |
| The panel closes if its middleware was removed or CSRF excludes it | `TestAPanelWithoutItsMiddlewareServesNothing`, `TestExcludingThePanelFromCSRFStopsItsWrites` |
| Source maps are never served | `TestNothingElseIsServed` |
| The panel closes if the web group signs in another user type by session | `TestAPanelCantShareTheSessionWithAnotherUserType` |
| A script injected into the page doesn't run | `ui/e2e/gate.spec.ts`, "the policy keeps an injected script from running" |

## What the application has to keep true

The panel signs in users of the type given to `wheelhouse.New`. Don't sign in a second user type by session anywhere in the application, a route group included: the session holds only an ID, so that type's user would open the panel as whoever has the same ID.
