---
name: wheelhouse
description: Builds and changes the wheelhouse-go admin panel - resources, list columns, form fields, policies, sign-in and the wheelhouse commands. Use when working under panel/, when a model should appear in the panel, or when the panel shows an error or refuses someone.
---

# The wheelhouse admin panel

Read the docs of the installed version before writing panel code. Names differ from other admin panels.

```sh
ls "$(go list -m -f '{{.Dir}}' github.com/iz-ahmad/wheelhouse-go)/docs"
```

| For | Read |
| --- | --- |
| Lists, columns, filters, tabs, forms, fields, layouts, the trash, policies, brand and translation | `resources.md` |
| Actions, on one record, on many and on none | `actions.md` |
| Very large tables: counting, cursor pages and indexes | `large-tables.md` |
| Who may open the panel, and signing in | `sign-in.md` |
| `wheelhouse:make-user`, `wheelhouse:make-resource`, `wheelhouse:doctor` | `commands.md` |
| What the installer changed, and doing it by hand | `installation.md` |
| Testing who sees and changes what | `testing.md` |

## A resource

A model is enough. List it in `panel/panel.go`:

```go
cfg.Resources = []resource.Resource{
	resource.Of[models.Tag](),
	Posts{},
}
```

To change what a resource shows, write a type and only the methods you need. `wheelhouse:make-resource Post` writes it, and `--table` and `--form` write out what the panel derived, ready to edit.

```go
// Posts is the panel's resource for models.Post.
type Posts struct{ resource.Base[models.Post] }

// Policy lets admins list and read posts, and nobody change them.
func (Posts) Policy() policy.Policy {
	return policy.For[models.User, models.Post]{
		ViewAny:    admins,
		View:       func(*models.Post) auth.Ability[models.User] { return admins() },
		AllRecords: true,
	}
}
```

A list searches its `Searchable` columns in the database. `Meta.EngineSearch` uses Meilisearch or Typesense instead, and needs `search:"text"` tags and the model in `Searchable`. `Ctrl+K` searches every resource that has a `Searchable` column; `Meta.NoGlobalSearch` leaves one out.

`Editable()` on a column changes its value where it is shown, by the form's field for it. `Detail` returns a `layout` of columns, the page a record is read on; without one it opens on its form.

`Actions` adds what people do besides editing: `action.Each` on a record and `action.Page` on none, each with `Can` where the resource has a policy. An `Each` action also runs on rows selected in the list unless it is `Single`. A function's own `model.Query` isn't scoped.

A list filters by its main columns without any code. `Filters` chooses the filters instead, and `Tabs` splits the list.

## Rules

- The panel is closed until `Config.CanAccess` allows someone. Don't widen it to make an error go away.
- `Config.AllowAll` lets everyone who may open the panel do everything with a resource that has no policy. Write a policy for each resource before anyone but admins gets in.
- An ability left nil refuses everyone.
- A model with a `deleted_at` has a trash: `Delete` moves a record there, and `Restore` and `ForceDelete` are abilities of their own. Your own queries still read the trash, so add `WhereNull("deleted_at")`.
- In an action, use the `ctx` it is given, and hold mail and HTTP calls with `db.AfterCommit`.
- Lists are exported as Excel or CSV only where a policy has `Export`. It takes every record the list matches, so give it to fewer people than `ViewAny`.
- With `Config.Exports.Queue`, a large export runs in a queue job: a `Scope` and tabs get the user but not the request, and an export whose query comes out different there is refused.
- A tab, a filter or a hidden column is not a permission. Keep records from people with `Scope`, and leave a column they mustn't see out of `Table`.
- Columns, fields and relationships are named by strings and checked at startup. Fix what the startup error names.
- Never show a password, token or other secret. Tag such a field `json:"-"`.
- After a change, run `wheelhouse:doctor` and the application's tests.
- Leave making and promoting accounts to a person: don't run `wheelhouse:make-user` yourself, and never write a password into a file.
