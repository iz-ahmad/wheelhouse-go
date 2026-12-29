package doctor_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/doctor"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type sprocket struct {
	model.Model
	ID   int64
	Name string
}

type heavyTag struct {
	model.Model
	ID     int64
	Name   string
	Weight int64
	Active bool
}

func (heavyTag) TableName() string { return "tags" }

type agedUser struct {
	model.Model
	ID   int64
	Name string
	Age  int64
}

func (agedUser) TableName() string { return "users" }

func read[T any](t *testing.T) *meta.Model {
	t.Helper()

	out, err := meta.Of(reflect.TypeFor[T]())
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func subject(t *testing.T, resources ...resource.Resource) doctor.Subject {
	t.Helper()

	var found problems.List
	built := screens.Build(resources, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	return doctor.Subject{Screens: built, User: read[testapp.User](t), App: &config.Config{}, Path: "/admin", Open: true}
}

func wrong(findings []doctor.Finding) []doctor.Finding {
	var out []doctor.Finding
	for _, f := range findings {
		if f.Level != doctor.Fine {
			f.Detail = ""
			out = append(out, f)
		}
	}

	return out
}

func problem(where, what, fix string) doctor.Finding {
	return doctor.Finding{Level: doctor.Problem, Where: where, What: what, Fix: fix}
}

func warning(where, what, fix string) doctor.Finding {
	return doctor.Finding{Level: doctor.Warning, Where: where, What: what, Fix: fix}
}

func TestExamine(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	tags := resource.Of[testapp.Tag]()
	production := func(change func(app *config.Config)) func(*doctor.Subject) {
		return func(s *doctor.Subject) {
			s.App.App.Env, s.App.App.URL = config.Production, "https://example.com"
			change(s.App)
		}
	}

	for name, test := range map[string]struct {
		resources []resource.Resource
		change    func(*doctor.Subject)
		want      []doctor.Finding
	}{
		"nothing wrong": {[]resource.Resource{tags}, nil, nil},
		"no table": {[]resource.Resource{resource.Of[sprocket]()}, nil, []doctor.Finding{
			problem("sprockets", "there is no such table.", `Run "migrate", or add a migration that creates it.`),
		}},
		"missing columns": {[]resource.Resource{resource.Of[heavyTag]()}, nil, []doctor.Finding{
			problem("tags", "the table has no weight, active columns, but doctor_test.heavyTag does.", `Run "migrate", or add a migration.`),
		}},
		"the user model": {nil, func(s *doctor.Subject) { s.User = read[agedUser](t) }, []doctor.Finding{
			problem("users", "the table has no age column, but doctor_test.agedUser does.", `Run "migrate", or add a migration.`),
		}},
		"closed": {[]resource.Resource{tags}, func(s *doctor.Subject) { s.Open = false }, []doctor.Finding{
			problem("Config.CanAccess", "it isn't set, so the panel is closed to everyone.", "Set it to say who may open the panel."),
		}},
		"broken": {nil, func(s *doctor.Subject) { s.Broken = errors.New("wheelhouse: the stack is wrong") }, []doctor.Finding{
			problem("panel", "wheelhouse: the stack is wrong", ""),
		}},
		"CSRF off for the panel": {[]resource.Resource{tags}, func(s *doctor.Subject) { s.Except = []string{"admin/*"} }, []doctor.Finding{
			problem("bootstrap/app.go", `middleware.ValidateCSRFToken's Except ("admin/*") leaves panel requests unchecked.`, "Remove the pattern: the panel's writes need the CSRF check."),
		}},
		"CSRF off for one resource": {[]resource.Resource{tags}, func(s *doctor.Subject) { s.Except = []string{"/admin/api/v1/resources/tags/*"} }, []doctor.Finding{
			problem("bootstrap/app.go", `middleware.ValidateCSRFToken's Except ("/admin/api/v1/resources/tags/*") leaves panel requests unchecked.`, "Remove the pattern: the panel's writes need the CSRF check."),
		}},
		"CSRF off elsewhere": {[]resource.Resource{tags}, func(s *doctor.Subject) { s.Except = []string{"webhooks/*", "*/stripe"} }, nil},
		"debug in production": {nil, production(func(app *config.Config) { app.App.Debug = true }), []doctor.Finding{
			problem("APP_DEBUG", "errors show their details to anyone.", "Set it to false."),
		}},
		"discard cache": {nil, production(func(app *config.Config) { app.Cache.Store = "discard" }), []doctor.Finding{
			problem("CACHE_STORE", "discard counts nothing, so guessing passwords isn't limited.", "Use database or redis."),
		}},
		"memory cache": {nil, production(func(app *config.Config) { app.Cache.Store = "memory" }), []doctor.Finding{
			warning("CACHE_STORE", "memory counts sign-in attempts in each process apart.", "Use database or redis with more than one."),
		}},
		"memory sessions": {nil, production(func(app *config.Config) { app.Session.Driver = "memory" }), []doctor.Finding{
			problem("SESSION_DRIVER", "memory signs everyone out at each restart.", "Use database or redis."),
		}},
		"cookie sessions": {nil, production(func(app *config.Config) { app.Session.Driver = "cookie" }), []doctor.Finding{
			warning("SESSION_DRIVER", "with cookie, signing out can't recall a copied session.", "Use database or redis."),
		}},
		"no https": {nil, production(func(app *config.Config) { app.App.URL = "http://example.com" }), []doctor.Finding{
			warning("APP_URL", "it isn't https.", "Serve the panel over HTTPS only."),
		}},
		"the same outside production": {nil, func(s *doctor.Subject) {
			s.App.App.Debug, s.App.Cache.Store, s.App.Session.Driver, s.App.App.URL = true, "discard", "memory", "http://localhost"
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := subject(t, test.resources...)
			if test.change != nil {
				test.change(&s)
			}
			if got := wrong(doctor.Examine(client.Context(), s)); !slices.Equal(got, test.want) {
				t.Errorf("got  %+v\nwant %+v", got, test.want)
			}
		})
	}
}

func TestARecordThatCantBeCreatedIsAWarning(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	s := subject(t, resource.Of[testapp.Product]())
	why := s.Screens[0].CreateWarning()
	if why == "" {
		t.Fatal("the products form is expected to lack a value")
	}

	want := []doctor.Finding{warning("products", "records can't be created: "+why, "")}
	if got := wrong(doctor.Examine(client.Context(), s)); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

type keptForGood struct{ resource.Base[testapp.Note] }

func (keptForGood) Meta() resource.Meta { return resource.Meta{NoTrash: true} }

// The panel hides a trashed user's row, but the application's own provider
// decides who signs in.
func TestUsersInTheTrashAreAWarning(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	moved := warning("notes",
		"deleting a user here moves it to the trash, but it can still sign in unless your user provider refuses it.",
		`Leave out rows with deleted_at in the provider. See "Users in the trash" in docs/sign-in.md.`)

	for what, tt := range map[string]struct {
		resource resource.Resource
		users    bool
		want     []doctor.Finding
	}{
		"users with a trash":   {resource.Of[testapp.Note](), true, []doctor.Finding{moved}},
		"deleted for good":     {keptForGood{}, true, nil},
		"something else's bin": {resource.Of[testapp.Note](), false, nil},
	} {
		s := subject(t, tt.resource)
		if tt.users {
			s.User = read[testapp.Note](t)
		}
		if got := wrong(doctor.Examine(client.Context(), s)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got  %+v\nwant %+v", what, got, tt.want)
		}
	}
}

func TestAnUnreadableDatabaseIsOneProblem(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	ctx, cancel := context.WithCancel(client.Context())
	cancel()

	want := []doctor.Finding{problem("database", "it can't be read.", "Check DATABASE_URL, and that the server is running.")}
	got := wrong(doctor.Examine(ctx, subject(t, resource.Of[testapp.Tag](), resource.Of[sprocket]())))
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

type tagView struct {
	model.Model
	ID   int64
	Name string
}

func (tagView) TableName() string { return "tag_views" }

// label is another model of the tags table.
type label struct {
	model.Model
	ID   int64
	Name string
}

func (label) TableName() string { return "tags" }

func TestALargeTableWithoutAnIndex(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())
	ctx := client.Context()
	of := func(resources ...resource.Resource) []doctor.Finding {
		return wrong(doctor.Examine(ctx, subject(t, resources...)))
	}
	rows := func(n int) []db.Values {
		out := make([]db.Values, n)
		for i := range out {
			out[i] = db.Values{"name": "n"}
		}

		return out
	}
	for range 10 {
		if err := db.Table("tags").Insert(ctx, rows(1000)...); err != nil {
			t.Fatal(err)
		}
	}
	if got := of(resource.Of[testapp.Tag]()); len(got) != 0 {
		t.Errorf("10,000 rows: %+v", got)
	}
	if err := db.Table("tags").Insert(ctx, rows(1)...); err != nil {
		t.Fatal(err)
	}
	want := []doctor.Finding{warning("tags", "has over 10,000 rows and no index for sorting by name.", `Add to a migration: t.Index("name")`)}
	// Two resources on one table say it once.
	if got := of(resource.Of[testapp.Tag](), resource.Of[label]()); !slices.Equal(got, want) {
		t.Errorf("10,001 rows: %+v, want %+v", got, want)
	}

	// MySQL commits at a create view, which would end the test's transaction.
	if dialect := db.From(ctx).Dialect(); dialect == db.SQLite || dialect == db.Postgres {
		if _, err := db.Unprepared(ctx, "create view tag_views as select * from tags"); err != nil {
			t.Fatal(err)
		}
		if got := of(resource.Of[tagView]()); len(got) != 0 {
			t.Errorf("a view has no indexes of its own: %+v", got)
		}
	}
}
