# Working on wheelhouse-go

## Constraints

- Go 1.27 or later and Laravel Go 0.5.0 or later. Follow the framework docs that ship inside the module: `$(go list -m -f '{{.Dir}}' go.laravel.com)/docs/`.
- The product is `wheelhouse-go`. Code identifiers are `wheelhouse`: the Go package, `WHEELHOUSE_*`, route names `wheelhouse.*`, the `wheelhouse::` view namespace. Import the package with that explicit name.
- The default panel path is `/admin`, with assets at `{path}/assets/`. Never use the bare word `admin` as an env, table or command prefix.
- Never name a Go package `middleware`. No package-level mutable state: tests run applications in parallel. `Register` must be idempotent: assign, never append to what an earlier call left.
- Use the framework's CSRF, session, auth, validation and errors, never private copies. Read time with `date.Now(ctx)`, not `time.Now()`.
- `go.laravel.com/internal/...` can't be imported. Anything that mirrors unexported behavior lives in `internal/meta` and has a contract test.
- Error text says what is wrong and how to fix it.
- Go tests live in external `_test` packages, use `laraveltest` and call `t.Parallel()`.
- UI tests select by role and accessible name, never CSS class. UI styles use logical properties (`ms-`, `pe-`, `start-`), never `ml-` or `left-`.
- Applications that install the module never need Node. `ui` builds to `dist/`, which is committed; source maps never are.
- No tags and no releases yet.
- Conventional Commits. No attribution lines in commits or pull request descriptions.
- Every pull request body has: What and why, How tested, Screenshots (or "N/A" and why), Security notes, Deviations from the plan. Only the owner merges.

## Gates

```sh
go test -race ./...
go vet ./...
golangci-lint run ./...
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the test databases.
