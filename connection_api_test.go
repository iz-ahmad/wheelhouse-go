package wheelhouse_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// elsewhereCategories picks a database in its scope.
type elsewhereCategories struct {
	resource.Base[testapp.Category]
}

func (elsewhereCategories) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.Number("team_id").Required())
}

func (elsewhereCategories) Policy() policy.Policy {
	may := func() auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return nil }
	}
	one := func(*testapp.Category) auth.Ability[testapp.User] { return may() }

	return policy.For[testapp.User, testapp.Category]{
		ViewAny: may, View: one, Create: may, Update: one, Delete: one,
		Scope: func(ctx context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
			return q.On(db.From(ctx))
		},
	}
}

func TestNothingIsWrittenWhereAScopePicksADatabase(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{elsewhereCategories{}})
	tools := testapp.Category{TeamID: 1, Name: "Tools"}
	seed(t, client, &tools)
	const list = "/admin/api/v1/resources/categories/records"
	record := list + "/" + strconv.FormatInt(tools.ID, 10)

	client.GetJSON(list).AssertStatus(http.StatusInternalServerError)
	client.PostJSON(list, map[string]any{"team_id": "1", "name": "Saws"}).AssertStatus(http.StatusInternalServerError)
	client.PutJSON(record, map[string]any{"team_id": "1", "name": "Axes"}).AssertStatus(http.StatusInternalServerError)
	client.DeleteJSON(record).AssertStatus(http.StatusInternalServerError)

	client.AssertDatabaseHas("categories", map[string]any{"id": tools.ID, "name": "Tools"}).
		AssertDatabaseMissing("categories", map[string]any{"name": "Saws"})
}
