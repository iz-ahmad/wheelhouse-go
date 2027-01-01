package wheelhouse_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type pickedProducts struct{ resource.Base[testapp.Product] }

func (pickedProducts) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable(),
		column.Badge("status"),
		column.Boolean("active").HiddenByDefault(),
	}
}

const (
	productViews   = "/admin/api/v1/resources/products/views"
	productColumns = "/admin/api/v1/resources/products/columns"
)

func saving(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	client := testapp.New(t, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{pickedProducts{}, teamCategories{}, refusedTags{}}
	}), with...)

	return as(t, client, "ana@example.com").WithHeader("Sec-Fetch-Site", "same-origin")
}

func as(t *testing.T, client *laraveltest.Client, email string) *laraveltest.Client {
	t.Helper()

	user := testapp.User{Name: email, Email: email}
	seed(t, client, &user)

	return client.ActingAs(&user)
}

func kept(t *testing.T, client *laraveltest.Client, name, query string) api.View {
	t.Helper()

	res := client.PostJSON(productViews, api.ViewInput{Name: name, Query: query})
	res.AssertStatus(http.StatusCreated)

	return decode[api.View](t, res)
}

func viewNames(t *testing.T, client *laraveltest.Client) []string {
	t.Helper()

	names := []string{}
	for _, v := range get[api.Views](t, client, "/resources/products/views").Views {
		names = append(names, v.Name)
	}

	return names
}

func view(id int64) string { return productViews + "/" + strconv.FormatInt(id, 10) }

func TestAViewIsSavedChangedAndRemoved(t *testing.T) {
	t.Parallel()

	client := saving(t)
	beta := kept(t, client, "beta", "tab=live")
	alpha := kept(t, client, "  Alpha  ", "filter=status:draft&sort=-name")
	kept(t, client, "Everything", "")

	if alpha.Name != "Alpha" || alpha.Query != "filter=status:draft&sort=-name" || alpha.ID == beta.ID {
		t.Errorf("saved %+v", alpha)
	}
	if got := viewNames(t, client); !slices.Equal(got, []string{"Alpha", "beta", "Everything"}) {
		t.Errorf("listed %q", got)
	}

	res := client.PutJSON(view(beta.ID), api.ViewInput{Name: "BETA", Query: "tab=drafts"})
	res.AssertOK()
	if got := decode[api.View](t, res); got != (api.View{ID: beta.ID, Name: "BETA", Query: "tab=drafts"}) {
		t.Errorf("changed to %+v", got)
	}

	client.DeleteJSON(view(alpha.ID)).AssertStatus(http.StatusNoContent)
	client.DeleteJSON(view(alpha.ID)).AssertNotFound()
	if got := viewNames(t, client); !slices.Equal(got, []string{"BETA", "Everything"}) {
		t.Errorf("left %q", got)
	}
}

func TestViewsArePersonal(t *testing.T) {
	t.Parallel()

	client := saving(t)
	mine := kept(t, client, "Mine", "")
	other := as(t, client, "bo@example.com")

	if got := viewNames(t, other); len(got) != 0 {
		t.Errorf("another user sees %q", got)
	}
	other.PutJSON(view(mine.ID), api.ViewInput{Name: "Theirs"}).AssertNotFound()
	other.DeleteJSON(view(mine.ID)).AssertNotFound()
	// A view belongs to the resource it was saved on.
	client.DeleteJSON("/admin/api/v1/resources/categories/views/" + strconv.FormatInt(mine.ID, 10)).AssertNotFound()
	client.PutJSON(productViews+"/first", api.ViewInput{Name: "x"}).AssertNotFound()
	if got := viewNames(t, client); !slices.Equal(got, []string{"Mine"}) {
		t.Errorf("mine are %q", got)
	}
}

func TestAViewIsChecked(t *testing.T) {
	t.Parallel()

	client := saving(t)
	kept(t, client, "Low stock", "")
	other := kept(t, client, "Other", "")
	kept(t, client, strings.Repeat("é", 60), strings.Repeat("a", 8000))

	for _, c := range []struct{ name, query, input string }{
		{"", "", "name"},
		{"   ", "", "name"},
		{strings.Repeat("é", 61), "", "name"},
		{"bad\x07name", "", "name"},
		{"LOW STOCK", "", "name"},
		{"long", strings.Repeat("a", 8001), "query"},
		{"broken", "search=%zz", "query"},
	} {
		client.PostJSON(productViews, api.ViewInput{Name: c.name, Query: c.query}).
			AssertStatus(http.StatusUnprocessableEntity).AssertInvalid(c.input)
	}
	client.PutJSON(view(other.ID), api.ViewInput{Name: "low stock"}).
		AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("name")

	for i := 3; i < 50; i++ {
		kept(t, client, "view "+strconv.Itoa(i), "")
	}
	client.PostJSON(productViews, api.ViewInput{Name: "one too many"}).
		AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("name")
	// The limit is on new ones.
	client.PutJSON(view(other.ID), api.ViewInput{Name: "Renamed"}).AssertOK()
}

func TestARefusedResourceHasNoViews(t *testing.T) {
	t.Parallel()

	client := saving(t)
	tags := "/admin/api/v1/resources/tags"

	client.GetJSON(tags + "/views").AssertForbidden()
	client.PostJSON(tags+"/views", api.ViewInput{Name: "x"}).AssertForbidden()
	client.PutJSON(tags+"/views/1", api.ViewInput{Name: "x"}).AssertForbidden()
	client.DeleteJSON(tags + "/views/1").AssertForbidden()
	client.PutJSON(tags+"/columns", api.ColumnChoice{Columns: map[string]bool{}}).AssertForbidden()
}

func TestAnotherSiteCantChangeViews(t *testing.T) {
	t.Parallel()

	client := saving(t)
	mine := kept(t, client, "Mine", "")
	foreign := client.WithHeader("Sec-Fetch-Site", "cross-site")

	foreign.PostJSON(productViews, api.ViewInput{Name: "x"}).AssertForbidden()
	foreign.PutJSON(view(mine.ID), api.ViewInput{Name: "x"}).AssertForbidden()
	foreign.DeleteJSON(view(mine.ID)).AssertForbidden()
	foreign.PutJSON(productColumns, api.ColumnChoice{Columns: map[string]bool{"status": false}}).AssertForbidden()
}

func TestColumnChoicesAreKept(t *testing.T) {
	t.Parallel()

	client := saving(t)
	choose := func(columns map[string]bool) map[string]bool {
		t.Helper()

		client.PutJSON(productColumns, api.ColumnChoice{Columns: columns}).AssertStatus(http.StatusNoContent)

		return get[api.Views](t, client, "/resources/products/views").Columns
	}

	// Unknown names, the first column and choices equal to the default are dropped.
	got := choose(map[string]bool{"name": false, "status": false, "active": true, "nope": true})
	if len(got) != 2 || got["status"] || !got["active"] {
		t.Errorf("kept %v", got)
	}
	if other := get[api.Views](t, as(t, client, "bo@example.com"), "/resources/products/views").Columns; len(other) != 0 {
		t.Errorf("another user has %v", other)
	}
	if got := choose(map[string]bool{"status": true, "active": false}); len(got) != 0 {
		t.Errorf("the defaults were kept as %v", got)
	}
	choose(map[string]bool{"active": true})
	if got := choose(map[string]bool{}); len(got) != 0 {
		t.Errorf("forgetting left %v", got)
	}
}

func TestAListSaysWhichColumnsStartHidden(t *testing.T) {
	t.Parallel()

	got := get[api.Resource](t, saving(t), "/resources/products")

	hidden := map[string]bool{}
	for _, c := range got.Columns {
		hidden[c.Name] = c.Hidden
	}
	if hidden["name"] || hidden["status"] || !hidden["active"] {
		t.Errorf("hidden: %v", hidden)
	}
	// A column nobody sees at first gets no filter of its own.
	names := []string{}
	for _, f := range got.Filters {
		names = append(names, f.Name)
	}
	if !slices.Equal(names, []string{"status"}) {
		t.Errorf("filters: %q", names)
	}
}

type hiddenFirst struct{ resource.Base[testapp.Tag] }

func (hiddenFirst) Table() []column.Column {
	return []column.Column{column.Text("name").HiddenByDefault()}
}

func TestTheFirstColumnCantBeHidden(t *testing.T) {
	t.Parallel()

	err := start(nil, wheelhouse.New(managing(hiddenFirst{})))

	want := `Table: "name" is the first column, the way into a record, and can't be hidden. Remove HiddenByDefault, or move it down.`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("started with %v", err)
	}
}

// Dropping a table commits a test's transaction on MySQL, so these two have a
// database of their own.
var ownDatabase = laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"})

func dropPanelTables(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	for _, table := range []string{"wheelhouse_views", "wheelhouse_preferences"} {
		if err := schema.Drop(client.Context(), table); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAListOpensWithoutThePanelsTables(t *testing.T) {
	t.Parallel()

	client := saving(t, ownDatabase)
	dropPanelTables(t, client)

	get[api.Resource](t, client, "/resources/products")
	get[api.Records](t, client, "/resources/products/records")
	client.GetJSON(productViews).AssertStatus(http.StatusInternalServerError)
}

func TestTheDoctorFindsMissingPanelTables(t *testing.T) {
	t.Parallel()

	client := serve(t, managing(resource.Of[testapp.Tag]()), ownDatabase)
	dropPanelTables(t, client)

	client.Command("wheelhouse:doctor").AssertExitCode(1).
		AssertOutputContains("wheelhouse_views: there is no such table. Run: laravel migrate").
		AssertOutputContains("wheelhouse_preferences: there is no such table. Run: laravel migrate")
}

func TestRegisteringTwiceAddsEachMigrationOnce(t *testing.T) {
	t.Parallel()

	options := testapp.Options(wheelhouse.New[testapp.User]())

	for range 2 {
		all, err := laravel.Migrations(options)
		if err != nil {
			t.Fatal(err)
		}
		var panel []string
		for _, m := range all {
			if strings.Contains(m.Name, "wheelhouse") {
				panel = append(panel, m.Name)
			}
		}
		want := []string{"2026_12_27_000001_create_wheelhouse_views_table", "2026_12_27_000002_create_wheelhouse_preferences_table", "2026_12_29_000001_create_wheelhouse_exports_table", "2026_12_30_000001_create_wheelhouse_runs_table"}
		if !slices.Equal(panel, want) {
			t.Errorf("the panel adds %q", panel)
		}
	}
}
