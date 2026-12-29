// Package saved keeps the panel's own rows: each user's saved views, column
// choices and exports. An application's records are read by internal/records alone.
package saved

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// MostViews is how many views a person can save on a resource.
const MostViews = 50

// What Add and Change refuse.
var (
	ErrNameTaken = errors.New("saved: the name is taken")
	ErrTooMany   = errors.New("saved: there are too many")
)

// There is one panel until an application can have more.
const panel = "default"

// Owner is whose rows are meant, and on which resource.
type Owner struct{ User, Resource string }

// View is one saved view of a list.
type View struct {
	ID    int64
	Name  string
	Query string
}

func (o Owner) views() *db.Query {
	return db.Table(viewsTable).WhereEq("panel", panel).WhereEq("user_id", o.User).WhereEq("resource", o.Resource)
}

// Views are the owner's, by name.
func Views(ctx context.Context, o Owner) ([]View, error) {
	views, err := o.views().Select("id", "name", "query").Get[View](ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the saved views: %w", err)
	}
	// Databases order text differently.
	slices.SortFunc(views, func(a, b View) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})

	return views, nil
}

// Add saves a view under a name the owner doesn't use yet, whatever its
// capitals.
func Add(ctx context.Context, o Owner, name, query string) (View, error) {
	views, err := Views(ctx, o)
	switch {
	case err != nil:
		return View{}, err
	case len(views) >= MostViews:
		return View{}, ErrTooMany
	case taken(views, name, 0):
		return View{}, ErrNameTaken
	}

	now := date.Now(ctx)
	id, err := db.Table(viewsTable).InsertGetID(ctx, db.Values{
		"panel": panel, "user_id": o.User, "resource": o.Resource, "name": name, "query": query,
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return View{}, written(err)
	}

	return View{ID: id, Name: name, Query: query}, nil
}

// Change renames a view and replaces what it opens.
func Change(ctx context.Context, o Owner, id int64, name, query string) (View, error) {
	views, err := Views(ctx, o)
	switch {
	case err != nil:
		return View{}, err
	case !slices.ContainsFunc(views, func(v View) bool { return v.ID == id }):
		return View{}, &db.NotFoundError{Table: viewsTable}
	case taken(views, name, id):
		return View{}, ErrNameTaken
	}

	if _, err := o.views().WhereEq("id", id).Update(ctx, db.Values{"name": name, "query": query, "updated_at": date.Now(ctx)}); err != nil {
		return View{}, written(err)
	}

	return View{ID: id, Name: name, Query: query}, nil
}

// Remove deletes one of the owner's views.
func Remove(ctx context.Context, o Owner, id int64) error {
	deleted, err := o.views().WhereEq("id", id).Delete(ctx)
	switch {
	case err != nil:
		return fmt.Errorf("deleting a saved view: %w", err)
	case deleted == 0:
		return &db.NotFoundError{Table: viewsTable}
	}

	return nil
}

func taken(views []View, name string, except int64) bool {
	return slices.ContainsFunc(views, func(v View) bool { return v.ID != except && strings.EqualFold(v.Name, name) })
}

// The unique index settles what two requests both found free.
func written(err error) error {
	if db.IsUniqueViolation(err) {
		return ErrNameTaken
	}

	return fmt.Errorf("saving a view: %w", err)
}

func (o Owner) columns() string { return "columns." + o.Resource }

func (o Owner) preference() *db.Query {
	return db.Table(preferencesTable).WhereEq("panel", panel).WhereEq("user_id", o.User).WhereEq("name", o.columns())
}

// Columns are the owner's choices, by column name: true shows one.
func Columns(ctx context.Context, o Owner) (map[string]bool, error) {
	value, err := o.preference().Value[string](ctx, "value")
	switch {
	case db.IsNotFound(err):
		return map[string]bool{}, nil
	case err != nil:
		return nil, fmt.Errorf("reading the column choices: %w", err)
	}

	shown := map[string]bool{}
	if err := json.Unmarshal([]byte(value), &shown); err != nil {
		return nil, fmt.Errorf("reading the column choices: %w", err)
	}

	return shown, nil
}

// KeepColumns replaces the owner's choices. Nothing to keep forgets them.
func KeepColumns(ctx context.Context, o Owner, shown map[string]bool) error {
	if len(shown) == 0 {
		if _, err := o.preference().Delete(ctx); err != nil {
			return fmt.Errorf("forgetting the column choices: %w", err)
		}

		return nil
	}

	value, err := json.Marshal(shown)
	if err != nil {
		return fmt.Errorf("saving the column choices: %w", err)
	}
	now := date.Now(ctx)
	row := db.Values{"panel": panel, "user_id": o.User, "name": o.columns(), "value": string(value), "created_at": now, "updated_at": now}
	if _, err := db.Table(preferencesTable).Upsert(ctx, []db.Values{row}, []string{"panel", "user_id", "name"}, []string{"value", "updated_at"}); err != nil {
		return fmt.Errorf("saving the column choices: %w", err)
	}

	return nil
}
