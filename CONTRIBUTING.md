# Contributing

Read [AGENTS.md](AGENTS.md) first: it lists the constraints every change follows.

## Gates

Every pull request passes these, locally and in CI:

```sh
go test -race ./...
go vet ./...
golangci-lint run ./...   # v2.16.0
shellcheck scripts/*.sh
```

## The tutorial

CI follows `docs/first-resource.md` in a new application, so that it stays true. It clones `laravel/go`, so it needs the network:

```sh
WHEELHOUSE_TUTORIAL=1 go test -run TestTheTutorial -v ./internal/tutorial
```

## The API description

After changing `internal/api`, run `go run ./tools/openapi` from the repository's root and commit `internal/api/openapi.json`. CI fails when it is out of date.

## The interface

`ui/` builds to `dist/`, which is committed so that applications never need Node. Use the Node version in `.node-version`: the compressed files depend on it.

```sh
npm ci --prefix ui && npm ci --prefix ui/codegen
npm --prefix ui run types   # after internal/api/openapi.json changes
npm --prefix ui run lint && npm --prefix ui run typecheck && npm --prefix ui test
npm --prefix ui run build   # commit dist/ with the change
npm --prefix ui run size    # the list's and the form's script stay within budget
node scripts/licenses.mjs   # after a dependency changes
```

## Dependency updates

Dependabot's pull requests don't rebuild what we commit, so CI can fail on them until someone does. Check out the branch, run what applies and commit the result to it:

```sh
GOWORK=off bash scripts/each-module.sh go mod tidy   # Go modules
npm ci --prefix ui && npm ci --prefix ui/codegen
npm --prefix ui run types && npm --prefix ui run build   # npm packages
node scripts/licenses.mjs   # any of them
```

## Browser tests

They build `examples/basic`, start it open and closed, and drive it in five projects. Run `npm run build` first if you changed `ui/src`.

```sh
(cd ui && npx playwright install chromium firefox webkit)
npm --prefix ui run e2e
SHOTS=1 npm --prefix ui run e2e   # also writes ui/e2e/.shots/ for a pull request
```

`ui/e2e/visual.spec.ts` compares screenshots with `ui/e2e/snapshots/`, in CI only, because fonts differ between machines. After a change that should look different, delete the images it names, let the `e2e chromium` job fail, and commit the new ones from its `playwright-chromium` artifact.

## Test databases

Tests run on in-memory SQLite unless `WHEELHOUSE_TEST_DATABASE_URL` names another database:

```sh
WHEELHOUSE_TEST_DATABASE_URL=postgres://user:password@127.0.0.1:5432/wheelhouse?sslmode=disable go test -count=1 ./...
WHEELHOUSE_TEST_DATABASE_URL=mysql://user:password@127.0.0.1:3306/wheelhouse go test -count=1 ./...
```

Use a login that may create databases: the tests run on numbered copies beside the one you name, such as `wheelhouse_test_1`. MariaDB URLs start with `mariadb://`.

## Search engines

A plain `go test ./...` needs no search service. The integration tests need Meilisearch on port 7700 and Typesense on port 8108, with their keys in `MEILISEARCH_KEY` and `TYPESENSE_API_KEY`:

```sh
go test -count=1 -tags integration ./internal/records ./internal/screens .
```

Each run uses indexes of its own and deletes them.

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `docs:`, `test:`, `ci:`, `chore:`.
- Write the test first.
- Name an incompatible API change in `CHANGELOG.md`, with what to write instead.
- Fill in the pull request template. Screenshots come from `scripts/pr-screenshots.sh <pr-number> <directory>`.
