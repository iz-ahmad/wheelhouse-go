# wheelhouse-go

An admin panel for [Laravel Go](https://go.laravel.com) applications.

**Not ready for use.** wheelhouse-go is in early development: there is no release, and anything may change.

So far it lists, filters (also by groups of conditions), totals, creates, edits, deletes and restores your models' records, on tables large and small, changes a value where it is shown, manages related records, runs your own actions on one record or many, exports lists as Excel or CSV files, all within your own policies, and keeps each person's saved views and choice of columns. Start with [your first resource](docs/first-resource.md), or see all of the [documentation](docs/README.md).

## Requirements

- Go 1.27 or later
- Laravel Go 0.7.0 or later
- SQLite, PostgreSQL, MySQL or MariaDB

Applications that install wheelhouse-go don't need Node.

## Install

In a Laravel Go application's root:

```sh
go run github.com/iz-ahmad/wheelhouse-go/cmd/install@latest
```

## Try the sample

```sh
cd examples/basic
cp .env.example .env && go run . key:generate
go run . migrate --seed && go run . serve
```

Open <http://127.0.0.1:8000/admin> and sign in as `admin@example.com` with the password `password`. `Ctrl+K` searches everything, and `?` lists the keyboard shortcuts. `support@example.com` may do less, and `member@example.com` may not open the panel.

An export of more than 10,000 records, and an action or delete over them, is done by a queue worker: run `go run . queue:work` beside the server. To try an export with the sample's few records, start both with `BASIC_EXPORT_DIRECT=3`. To try a run, fill the sample again with `BASIC_SAMPLE_PRINTS=12000 go run . migrate:fresh --seed`.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). To report a security problem, see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
