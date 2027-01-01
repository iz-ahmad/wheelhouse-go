# Relationships

The panel reads relationships from your model's struct, so most of what follows needs no code. Each related model needs a resource of its own: its policy decides what is listed, offered and changed. The one exception is a `belongs_to` column, which can name its record without one.

| Relationship | In a form | On a record's page | As a column |
| --- | --- | --- | --- |
| `belongs_to` | a picker | | yes |
| `has_one`, `morph_one` | | a table | yes |
| `has_many`, `morph_many` | | a table | yes |
| `has_one_through`, `has_many_through` | | a table | yes |
| `of_many` | | | yes |
| `belongs_to_many`, `morph_to_many`, `morphed_by_many` | a picker | a table | yes |
| `morph_to` | a type, then a record | | yes |

## Tables on a record's page

A record's page lists its related records with the related resource's columns, search, sorting, pages and record actions. Without a `Relations` method there is a table for every relationship above whose model has a resource, except a many-to-many whose join row holds nothing but the keys: the form picks those.

Write the method to choose them, name them or limit them. An empty list shows none:

```go
func (Projects) Relations() []relation.Relation {
	return []relation.Relation{
		relation.Of("environments"),
		relation.Of("deployments").Label("History").ReadOnly(),
		relation.Of("members"),
	}
}
```

`ReadOnly` leaves out **New**, **Attach**, **Detach** and changing a join row through the table. It doesn't change what the related resource's policy allows on a record.

**New** and **Edit** open in a dialog, with the related resource's form. The panel fills in what ties the record to its parent, whatever the request says, and the table leaves out the column that would repeat the parent's name. There is no **New** for a through relationship, one with `scope=`, or a many-to-many whose join row needs values, and a `has_one` offers it only while it is empty.

A table shows only what the related resource's `Scope` allows, never records in the trash, and only to someone who may view the parent. `New` and `Edit` need the related resource's `Create` and `Update`.

## Many-to-many

### Picking them in the form

A derived form has a picker for each many-to-many relationship whose join row holds only the keys. In a written form, add it:

```go
field.BelongsToMany("tags")
```

Saving attaches what was added and detaches what was removed. A record the user may not see is never named, and stays linked. A picker holds up to 100 records the user can see; with more it is read only, so give the relationship a table with `relation.Of("tags")` in `Relations`. The method replaces the derived tables, so name the others you want to keep.

### Join rows with columns of their own

A join struct with more than the keys gets a table instead, with **Attach**, **Detach** and a dialog for the row's values. The inputs follow the join struct's columns; `Pivot` writes them yourself:

```go
relation.Of("products").Pivot(
	field.Decimal("price").Label("Supply price").Required().Min(0),
	field.Text("note").Max(200),
)
```

A join column that has no default and can't be null has to be among the inputs, or the panel doesn't start; a `ReadOnly` table needs none. Attaching a record that is linked already leaves its join row as it is, and saving the dialog writes only the values you changed.

Attaching, detaching, changing a join row and making a record that gets linked change the parent's links, so they need the parent's `Update`. Only records the related resource shows the user, outside the trash, can be attached.

## Columns

A list can show a related record's column, such as `category.name` or `tags.name`. See [columns of related records](resources.md#columns-of-related-records).

## `morph_to`

A `morph_to` field holds a record of any of several models:

```go
type Notable interface{ NotableName() string }

type Note struct {
	model.Model
	ID          int64
	Title       string
	SubjectType string
	SubjectID   int64
	Subject     Notable `model:"morph_to"`
}
```

The panel offers the models that implement the interface and have a resource, named as their resource names one record. The user picks a type, then a record of it. A derived form has this one field in place of `subject_type` and `subject_id`; in a written form it is `field.MorphTo("subject")`. A derived table shows the subject's title, and `column.Text("subject")` does in a written one.

Add each target to `Morphs` in your application's options, as the framework needs for its own loading:

```go
laravel.Options{
	Morphs: []any{models.Product{}, models.Customer{}},
}
```

Only a record of a type the user may view, inside that resource's `Scope` and outside the trash, can be picked. A record that already points at something keeps it when saved, even if the user can't see it, and shows it as a record they can't see. One in the trash is still named.

For a subject that may be empty, make both columns pointers, `*string` and `*int64`, and nullable.

A `morph_to` can't be sorted, searched, filtered or edited in a list, isn't a field of an action's form or a join row's, and a `VisibleWhen` condition can't read it.

## Startup checks

Startup stops, naming the fix, when a relationship listed in `Relations` or a form doesn't exist or is of the wrong kind, when its model has no resource, when two `morph_to` targets share a morph name, and when a column the panel would have to fill in is missing.
