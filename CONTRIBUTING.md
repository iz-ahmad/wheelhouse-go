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

## The API description

After changing `internal/api`, run `go run ./tools/openapi` from the repository's root and commit `internal/api/openapi.json`. CI fails when it is out of date.

## Test databases

Tests run on in-memory SQLite unless `WHEELHOUSE_TEST_DATABASE_URL` names another database:

```sh
WHEELHOUSE_TEST_DATABASE_URL=postgres://user:password@127.0.0.1:5432/wheelhouse?sslmode=disable go test -count=1 ./...
WHEELHOUSE_TEST_DATABASE_URL=mysql://user:password@127.0.0.1:3306/wheelhouse go test -count=1 ./...
```

Use a login that may create databases: the tests run on numbered copies beside the one you name, such as `wheelhouse_test_1`. MariaDB URLs start with `mariadb://`.

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `docs:`, `test:`, `ci:`, `chore:`.
- Write the test first.
- Name an incompatible API change in `CHANGELOG.md`, with what to write instead.
- Fill in the pull request template. Screenshots come from `scripts/pr-screenshots.sh <pr-number> <directory>`.
