# Commands

To install the panel, see [installation.md](installation.md).

Once the panel is registered, your application has these commands. Run them as you run its own: `laravel wheelhouse:doctor`, `go run . wheelhouse:doctor`, or `./app wheelhouse:doctor` on a built binary.

## `wheelhouse:make-user`

Creates a user who can sign in to the panel, or lets an existing one in.

```sh
laravel wheelhouse:make-user
```

It asks for the email, the name and the password, twice. Users who sign in by another column are asked for that instead, and for the email too when your model has one.

| Option | What it does |
| --- | --- |
| `--login` | What the user signs in by, such as their email |
| `--name` | The user's name |
| `--email` | The user's email, when users sign in by something else |
| `--password-stdin` | Reads the password from standard input |
| `--grant` | Lets an existing user open the panel |

The password needs what your application's password rule asks for, 8 characters unless you changed it. There is no option that takes it: options stay in your shell's history and show in the process list.

### Who the new user is

The command fills in the login, the name, the email and the password, and then calls `Config.Grant`, which you write to match `CanAccess`. See [signing in](sign-in.md#who-gets-in). Only the user's own columns are saved, so a relationship that `Grant` fills, such as a list of roles, isn't. Without `Grant` the user is created. Either way the command reads the user back and says if they still can't open the panel.

### An account that exists

For a login that already has an account, the command asks whether to let them in, and saves only the user's own columns that `Grant` changes. Their password and name stay as they are.

### Without a terminal

In a script or a deployment, pass everything and pipe the password from your secret store:

```sh
printf '%s' "$ADMIN_PASSWORD" | ./app wheelhouse:make-user -n --name Ana --login ana@example.com --password-stdin
```

`-n` asks nothing: a missing value is an error, and an existing account is changed only with `--grant`. At the prompt, spaces at either end of a password are dropped; `--password-stdin` keeps them.

The command exits 0 when it has done what it can, including when it says the user can't open the panel yet, so read its messages. It exits 1 when it couldn't, and 2 when it was called wrongly.

A user model without a column for the login or the password, or with fields the database requires that the command doesn't know, has to be created by your own code.

## `wheelhouse:make-resource`

Writes a resource for a model, to change what the panel shows. Run it where the application's source is.

```sh
laravel wheelhouse:make-resource Post
```

It writes `type Posts` in `panel/posts.go` and puts `Posts{}` in your list of resources, in place of `resource.Of[models.Post]()`. If it can't find the list, or `resource.Of` isn't written in the list itself, it prints what to change. A resource of yours that already manages the model, under any name, is added to instead. What exists is left alone, so running it again changes nothing.

| Option | Adds |
| --- | --- |
| `--table` | `Table`, with the columns the panel derived |
| `--form` | `Form`, with the fields and layout the panel derived |
| `--policy` | `Policy`, which refuses everyone until you fill it in |

A policy is also written when `Config.AllowAll` is off, because the application wouldn't start without one.

Written screens show what the derived ones did, but no longer follow the model: add a new column to them yourself. A written form also saves a text column it leaves out as empty, where a derived one refuses to create the record.

A resource trimmed with `Except` or `Only` gets `Table` and `Form` without asking, so that what was left out stays out.

## `wheelhouse:doctor`

Checks what would stop the panel from working, or make it unsafe to run.

```sh
laravel wheelhouse:doctor
```

| It reports | As |
| --- | --- |
| A database that can't be read | problem |
| A model's table or column that the database doesn't have, the user's included | problem |
| `wheelhouse_views` or `wheelhouse_preferences` missing, before `laravel migrate` | problem |
| `CanAccess` not set, which closes the panel | problem |
| A missing web middleware, or a CSRF exception that covers the panel | problem |
| A resource with `EngineSearch` whose model isn't in `Searchable`, whose search service doesn't answer, or whose index is empty while the table isn't | problem |
| A resource whose records can't be created, and why | warning |
| A resource with `EngineSearch` whose model has `SearchIndexed` | warning |
| With `Exports.Queue`: a queue that is `sync`, `discard` or not set up. With it or `Actions.Queue`: no `jobs` table on the default database | warning |
| A table of over 10,000 rows with no index for a sort, a filter or the trash its list uses, with the migration lines that add them (see [Large tables](large-tables.md#indexes)) | warning |
| In production: `APP_DEBUG` on, the `discard` cache, the `memory` session driver | problem |
| In production: the `memory` cache, the `cookie` session driver, an `APP_URL` without https | warning |

It also lists what each screen derived from a model shows, what its form writes, and which columns are left out: secrets, fields tagged `json:"-"` and types the panel doesn't support. Read that list after adding a column.

It exits 1 when there is a problem, so a deployment can stop on it. Warnings alone exit 0. `-v` also shows what was fine, and the database's own error.
