# wheelhouse-go

@AGENTS.md

The design, plans, decisions and progress live in a private repository, `iz-ahmad/wheelhouse-go-workspace`, checked out as `docs/plans/`, which this repository ignores:

```sh
git clone https://github.com/iz-ahmad/wheelhouse-go-workspace.git docs/plans
```

Commit and push there after every change to them, with the same one-line messages. `git clean -x` here would delete whatever wasn't pushed.

## Documents

- Design (the spec): `docs/plans/design/wheelhouse-go-design.md`
- Plans, one per milestone or slice: `docs/plans/milestones/<milestone>/YYYY-MM-DD-<name>.md`
- Decisions made while building, written down when a slice ends: `docs/plans/decisions/YYYY-MM-DD-<slice>.md`
- Progress: `docs/plans/progress.md`
- Drafts of issues and reports for other projects: `docs/plans/drafts/`

## Keep the progress doc in sync

Update `docs/plans/progress.md` after each task, and after anything else that changes a status: a new plan, a PR opened, reviewed or merged, a task added, dropped or moved, a decision made. Every task is listed there with its status and the plan that covers it.

## Before changing code

Laravel Go is in beta and changes often. Before a piece of work that changes code, check once for anything new in it and in Go, and take in what affects the project:

- Laravel Go: `go list -m -versions go.laravel.com` for releases, and `go mod download -json go.laravel.com@latest` for the folder holding the newest `docs/`.
- Go: the newest version at `https://go.dev/VERSION?m=text` and its notes at `https://go.dev/doc/devel/release`.

## Coding rules

These matter most day to day. The constraints in `AGENTS.md` apply too. When a rule here and the framework's docs disagree, the docs win and we fix the rule.

### Go

- Return errors, don't panic. Wrap with context and `%w`: `fmt.Errorf("loading post %s: %w", id, err)`. Check with `errors.Is` and `errors.As`, never by comparing text. Never drop an error with `_` unless a comment says why.
- Handle an error once: return it or report it, not both.
- `ctx` is the first parameter and is passed on. Never store it in a struct, and never use `context.Background()` where a caller's context exists: it carries the application, the user and the transaction.
- Accept small interfaces, return concrete types. Define an interface where it is used, and only when there is a second implementation or a boundary to cross.
- Make the zero value useful or safe. For anything about access, the zero value means "no".
- Copy slices and maps that come from or go to a caller. Chained builder methods return a changed copy.
- Never start a bare `go` statement: use the `task` package or `r.Background`, which carry the context and recover panics.
- Export only what an application needs, with a doc comment that starts with its name. Everything else goes in `internal/`.
- Return early instead of nesting. Short, lowercase package names; no `utils`, `helpers` or `common`.

### Laravel Go

- Look for the framework's own way first (validation, auth, pagination, cache, `str`, `date`, `lang`). Write our own only when there is none.
- A handler is `func(r *web.Request) *web.Response`: read input, call something, answer. Fail with `web.Fail(err)`; an error picks its status with `StatusCode()`. Keep logic below the handler, taking `ctx`.
- Pass `r` as the context in handlers. Inside `db.Transaction`, use the callback's `ctx` for every call: `r` runs outside the transaction.
- Writes that belong together share one transaction. Slow or outside work (mail, HTTP) stays out of it.
- `model.Update`, `Create` and `Delete` on one record run hooks and events; bulk writes on a query skip them. Choose on purpose.
- Queries are bounded: paginate or limit, load relationships in one query and not in a loop, and count only when the number is shown.
- Conditions with `Or…` go inside `WhereGroup` or `Scope`, so they can't widen the rest of the query.
- Read settings in `Register` through `app.Env()`, not with `os.Getenv` while serving.
- Behavior must be the same on SQLite, PostgreSQL, MySQL and MariaDB. Test a new kind of query on all of them.

### Security

- Closed by default: no rule means no access. A failing check is an error, never access.
- Check permission on the server for every read and write. Hiding a button is not a check. A record outside the user's scope answers 404.
- Never trust input: validate type, size and allowed values on the server. Column names, sort keys and file paths from a request are matched against a list we made, never used as they come.
- Values go in as bound parameters. Never build SQL from strings.
- Write only the fields a form declares, never whatever the request sent.
- Never put secrets in responses, logs, error text or the repository. Select only the columns that are needed.
- Never turn input into `template.HTML` or `dangerouslySetInnerHTML`. No inline scripts or styles without the nonce, and never loosen the Content Security Policy.
- Redirect only to paths on this site. State changes only through POST, PUT, PATCH or DELETE, with CSRF on.
- Limit what a request can cost: page size, text length, upload size, attempts.

### Interface

- Take API types from the generated schema, never by hand. No `any`, and no `!` to silence the compiler.
- Server data lives in the query cache and list state in the URL. Don't copy either into component state.
- Semantic HTML first. Everything works with the keyboard, has visible focus and an accessible name.
- Every screen has loading, empty and error states, and never loses what the user typed.
- All text goes through `m()`.

### Tests

- Write the failing test first. A bug fix starts with a test that reproduces it.
- Test behavior through the public API or HTTP, not internals. Cover the refused and invalid cases as well as the working one.
- A new security default gets a test and a row in `SECURITY.md`.
- Never weaken, skip or delete a test to get a green run.

## Comments in code

- Code should explain itself through names and structure. No inline comment unless the code can't be understood without it, such as the reason for something non-obvious.
- Keep a needed comment brief. That goes for Go doc comments on exported identifiers too.

## Writing PR bodies, comments and commit messages

- Write as the project's own developers, in first person: "I" or "we". "Have to decide", not "Please decide". "What we have to review", not "You should review".
- Never mention agents, AI or AI tools, anywhere in them. No AI attribution or co-author lines anywhere.
- After a review, add one short comment: the review fixes done, and what is left. Nothing else.
- Commit messages are always one line, `type: what changed`, as descriptive as it needs to be, with no body and no scope: `feat: add ...`, never `feat(ui): add ...`.
- PR titles have the same form, one line that says what the PR adds or fixes in enough detail to know it without opening it: `feat: read, create, update and delete records over the panel's API`, not `feat: add records`.
- One file per commit. A commit holds several files only when the changes must land together.
- `gh pr edit` can fail on this repository and leave the old text. Update a body with `gh api -X PATCH repos/iz-ahmad/wheelhouse-go/pulls/N -F body=@file` and read it back.

## Git

- The default branch is `master`.
- Only the owner merges.
