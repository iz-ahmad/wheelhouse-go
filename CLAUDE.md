# wheelhouse-go

@AGENTS.md

`docs/plans/` is local only and ignored by git. `git clean -x` would delete the only copy.

## Documents

- Design (the spec): `docs/plans/wheelhouse-go-design.md`
- Plans, one per milestone or slice: `docs/plans/YYYY-MM-DD-<name>.md`
- Progress: `docs/plans/progress.md`

## Keep the progress doc in sync

Update `docs/plans/progress.md` after each task, and after anything else that changes a status: a new plan, a PR opened, reviewed or merged, a task added, dropped or moved, a decision made. Every task is listed there with its status and the plan that covers it.

## Before changing code

Laravel Go is in beta and changes often. Before a piece of work that changes code, check once for anything new in it and in Go, and take in what affects the project:

- Laravel Go: `go list -m -versions go.laravel.com` for releases, and `go mod download -json go.laravel.com@latest` for the folder holding the newest `docs/`.
- Go: the newest version at `https://go.dev/VERSION?m=text` and its notes at `https://go.dev/doc/devel/release`.

## Comments in code

- Code should explain itself through names and structure. No inline comment unless the code can't be understood without it, such as the reason for something non-obvious.
- Keep a needed comment brief. That goes for Go doc comments on exported identifiers too.

## Writing PR bodies, comments and commit messages

- Write as the project's own developers, in first person: "I" or "we". "Have to decide", not "Please decide". "What we have to review", not "You should review".
- Never mention agents, AI or AI tools, anywhere in them. No AI attribution or co-author lines anywhere.
- After a review, add one short comment: the review fixes done, and what is left. Nothing else.
- Commit messages are always one line: a Conventional Commit subject, as descriptive as it needs to be, with no body.
- One file per commit. A commit holds several files only when the changes must land together.
- `gh pr edit` can fail on this repository and leave the old text. Update a body with `gh api -X PATCH repos/iz-ahmad/wheelhouse-go/pulls/N -F body=@file` and read it back.

## Git

- The default branch is `master`.
- Only the owner merges.
