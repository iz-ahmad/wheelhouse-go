# Installing

For an application on [Laravel Go](https://go.laravel.com). wheelhouse-go is in development: there is no release yet.

## Requirements

- Go 1.27 or later and Laravel Go 0.5.0 or later.
- SQLite, PostgreSQL, MySQL or MariaDB.
- [Session authentication](https://go.laravel.com/docs/authentication) in `bootstrap/app.go`, with a user model in `models/`. A new application has both.

## Install

In the application's root:

```sh
go run github.com/iz-ahmad/wheelhouse-go/cmd/install@latest
```

It prints every change before making it, and asks. Then:

```sh
laravel migrate
laravel wheelhouse:make-user
laravel serve
```

Open <http://localhost:8000/admin>. Without the `laravel` command, use `go run .` in its place.

## What changes

| File | Change |
| --- | --- |
| `models/user.go` | An `IsAdmin` field, hidden from every response. A model with a boolean `IsAdmin` or `Admin` keeps its own, and everyone it is true for gets in |
| `database/migrations/` | A migration adding `is_admin`, `false` for everyone |
| `panel/panel.go` | Who may open the panel, and a resource for each model you picked |
| `bootstrap/app.go` | The panel in `Packages` |
| `.agents/skills/wheelhouse/SKILL.md`, `AGENTS.md` | The skill file, which tells coding agents how to work on the panel |

If a file can't be written, the ones already written are put back.

A file that exists is added to only where this table says, and `panel/panel.go` and the skill file are never changed once they exist. If one file can't be edited safely, nothing is written and the installer shows the lines to add yourself. Run it again afterwards. Running it twice changes nothing.

Every admin may do everything with every model in the panel, because `panel.go` sets `Config.AllowAll`. Before anyone else gets in, give each resource a [policy](resources.md#say-who-may-see-what).

The list of users can't create one, as a password isn't a form field. Use [`wheelhouse:make-user`](commands.md#wheelhousemake-user).

## Options

| Option | What it does |
| --- | --- |
| `--models Post,Tag` | Picks the models instead of asking |
| `--sqlite` | Uses SQLite in place of PostgreSQL: changes the driver, sets `DATABASE_URL` in `.env` and `.env.example`, keeping the old line as a comment, and ignores the database file in Git |
| `--dry-run` | Prints the changes and makes none |
| `-n` | Asks nothing |

## An application that already has users

Nobody is an admin after the migration. Let someone in by their login:

```sh
laravel wheelhouse:make-user --login ana@example.com --grant
```

## By hand

Add the module with `go get github.com/iz-ahmad/wheelhouse-go@latest`, then write `panel/panel.go`:

```go
// Configure says who may use the panel and what it shows.
func Configure(cfg *wheelhouse.Config[models.User]) {
	cfg.CanAccess = func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsAdmin)
	}
	cfg.Grant = func(user *models.User) { user.IsAdmin = true }

	// Whoever may open the panel may do everything with a resource that has no
	// policy.
	cfg.AllowAll = true
	cfg.Resources = []resource.Resource{
		resource.Of[models.User](),
	}
}
```

Add it to the options in `bootstrap/app.go`:

```go
Packages: []laravel.Package{wheelhouse.New(panel.Configure)},
```

Give the user model the flag:

```go
IsAdmin bool `json:"-" db:",default"`
```

And add its column in a migration:

```go
func addIsAdminToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(t *schema.Blueprint) {
		t.Boolean("is_admin").Default(false)
	})
}
```

Any other way of saying who is an admin works too, such as a role or a team: change `CanAccess` and `Grant`. See [signing in](sign-in.md#who-gets-in).

## Upgrading

```sh
go get github.com/iz-ahmad/wheelhouse-go@latest
laravel migrate
```

The panel has two tables of its own: `wheelhouse_views` for [saved views](resources.md#saved-views) and `wheelhouse_preferences` for [column choices](resources.md#choosing-columns). `laravel migrate` creates them, in a new installation too. Until it has run, lists open with their default columns, the Views menu says that views couldn't be loaded, and [`wheelhouse:doctor`](commands.md#wheelhousedoctor) reports the missing tables.

## Taking it out

Remove the panel from `Packages` in `bootstrap/app.go`, then delete `panel/`, `.agents/skills/wheelhouse/` and its line in `AGENTS.md`, and run `go mod tidy`. Keep `is_admin` if your own code reads it, or drop it in a new migration. `wheelhouse_views` and `wheelhouse_preferences` can be dropped the same way.
