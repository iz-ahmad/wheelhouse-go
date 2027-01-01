package wheelhouse_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/relation"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type teamProjects struct{ resource.Base[testapp.Project] }

// Team 1's projects may be seen, and the one called locked not opened.
func (teamProjects) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Project]{
		ViewAny: everyone,
		View: func(p *testapp.Project) auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error {
				if p.Name == "locked" {
					return auth.Deny("no")
				}

				return nil
			}
		},
		Scope: func(_ context.Context, q *model.Builder[testapp.Project]) *model.Builder[testapp.Project] {
			return q.Where("team_id", "=", 1)
		},
	}
}

type tabbedEnvironments struct {
	resource.Base[testapp.Environment]
}

func (tabbedEnvironments) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.Number("project_id").Required())
}

// The first tab, which a list opens on, keeps nothing.
func (tabbedEnvironments) Tabs() []tab.Tab {
	return []tab.Tab{tab.Where("none", func(_ context.Context, q *model.Builder[testapp.Environment]) *model.Builder[testapp.Environment] {
		return q.Where("id", "<", 0)
	}), tab.All()}
}

type typedAttachments struct {
	resource.Base[testapp.Attachment]
}

func (typedAttachments) Form() layout.Node {
	return layout.Stack(field.Text("attachable_type"), field.Number("attachable_id"), field.Text("name").Required())
}

type relatedSet struct {
	client                      *laraveltest.Client
	mine, other, hidden, locked testapp.Project
	first, elsewhere, unseen    testapp.Environment
}

func relatedPanel(t *testing.T) relatedSet {
	t.Helper()

	r := relatedSet{client: panelOf(t, []resource.Resource{
		teamProjects{}, tabbedEnvironments{}, resource.Of[testapp.Deployment](), resource.Of[testapp.Video](), typedAttachments{},
		resource.Of[testapp.User](), resource.Of[testapp.Profile](),
	})}
	r.mine, r.other = testapp.Project{TeamID: 1, Name: "mine"}, testapp.Project{TeamID: 1, Name: "other"}
	r.hidden, r.locked = testapp.Project{TeamID: 2, Name: "hidden"}, testapp.Project{TeamID: 1, Name: "locked"}
	seed(t, r.client, &r.mine, &r.other, &r.hidden, &r.locked)
	for i := range 12 {
		env := testapp.Environment{ProjectID: r.mine.ID, Name: fmt.Sprintf("env %02d", i)}
		seed(t, r.client, &env)
		if i == 0 {
			r.first = env
		}
	}
	r.elsewhere = testapp.Environment{ProjectID: r.other.ID, Name: "elsewhere"}
	r.unseen = testapp.Environment{ProjectID: r.hidden.ID, Name: "unseen"}
	seed(t, r.client, &r.elsewhere, &r.unseen)

	return r
}

func through(parent, relation string, key int64) string {
	return "?via=" + url.QueryEscape(parent+"/"+relation+"/"+strconv.FormatInt(key, 10))
}

const environments = "/admin/api/v1/resources/environments"

func cellNames(records api.Records) []string {
	var out []string
	for _, record := range records.Data {
		if value := record.Cells["name"].Value; value != nil {
			out = append(out, *value)
		}
	}

	return out
}

func environment(t *testing.T, client *laraveltest.Client, id int64) testapp.Environment {
	t.Helper()

	found, err := model.Query[testapp.Environment]().Find(client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestATableListsOnlyTheParentsRecords(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	base := "/resources/environments/records" + through("projects", "environments", r.mine.ID)

	page := get[api.Records](t, r.client, base+"&per_page=10&sort=name")
	if *page.Total != 12 || len(page.Data) != 10 || !page.HasMore || cellNames(page)[0] != "env 00" || page.Tab != "" {
		t.Errorf("first page: %d of %d, tab %q: %v", len(page.Data), *page.Total, page.Tab, cellNames(page))
	}
	if second := get[api.Records](t, r.client, base+"&per_page=10&sort=name&page=2"); !slices.Equal(cellNames(second), []string{"env 10", "env 11"}) {
		t.Errorf("second page: %v", cellNames(second))
	}
	if found := get[api.Records](t, r.client, base+"&search="+url.QueryEscape("env 1")+"&sort=name"); !slices.Equal(cellNames(found), []string{"env 10", "env 11"}) {
		t.Errorf("search: %v", cellNames(found))
	}
	// The resource's own list opens on a tab that keeps nothing; a table doesn't.
	if own := get[api.Records](t, r.client, "/resources/environments/records"); len(own.Data) != 0 {
		t.Errorf("the list: %v", cellNames(own))
	}
	if asked := get[api.Records](t, r.client, base+"&tab=none"); len(asked.Data) != 0 {
		t.Errorf("a tab asked for: %v", cellNames(asked))
	}
}

func TestAViaThatCantBeReadGivesNothing(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	mine := strconv.FormatInt(r.mine.ID, 10)
	for _, c := range []struct {
		resource, via string
		status        int
	}{
		{"environments", "projects/environments/" + strconv.FormatInt(r.hidden.ID, 10), http.StatusNotFound},
		{"environments", "projects/environments/999999", http.StatusNotFound},
		{"environments", "projects/environments/abc", http.StatusNotFound},
		{"environments", "nope/environments/" + mine, http.StatusNotFound},
		{"environments", "projects/nope/" + mine, http.StatusNotFound},
		{"environments", "projects/environments", http.StatusNotFound},
		{"environments", "projects//" + mine, http.StatusNotFound},
		{"environments", "", http.StatusNotFound},
		// The relationship's records are another resource's.
		{"deployments", "projects/environments/" + mine, http.StatusNotFound},
		{"environments", "projects/environments/" + strconv.FormatInt(r.locked.ID, 10), http.StatusForbidden},
	} {
		path := "/admin/api/v1/resources/" + c.resource + "/records?via=" + url.QueryEscape(c.via)
		if res := r.client.GetJSON(path); res.Status != c.status {
			t.Errorf("GET %s via %q: %d %s", c.resource, c.via, res.Status, res.Body)
		}
		if res := r.client.PostJSON(path, map[string]any{"name": "planted"}); res.Status != c.status {
			t.Errorf("POST %s via %q: %d %s", c.resource, c.via, res.Status, res.Body)
		}
	}
	if planted, err := model.Query[testapp.Environment]().WhereEq("name", "planted").Count(r.client.Context()); err != nil || planted != 0 {
		t.Errorf("planted %d: %v", planted, err)
	}
}

func TestViaIsRefusedWhereItIsntRead(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	via := through("projects", "environments", r.mine.ID)
	key := "/records/" + strconv.FormatInt(r.first.ID, 10)

	for _, path := range []string{"", "/matching", "/totals", "/tabs", "/form", key} {
		r.client.GetJSON(environments + path + via).AssertStatus(http.StatusUnprocessableEntity)
	}
	r.client.PostJSON(environments+"/export"+via, map[string]any{"format": "csv", "columns": []string{"name"}}).AssertStatus(http.StatusUnprocessableEntity)
	r.client.DeleteJSON(environments+key+via, nil).AssertStatus(http.StatusUnprocessableEntity)
	r.client.PatchJSON(environments+key+via, map[string]any{}).AssertStatus(http.StatusUnprocessableEntity)
	if environment(t, r.client, r.first.ID).DeletedAt != nil {
		t.Error("the record was deleted")
	}
}

func TestCreatingThroughARelationSetsTheParent(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	via := environments + "/records" + through("projects", "environments", r.mine.ID)

	// On its own page the parent has to be chosen.
	r.client.PostJSON(environments+"/records", map[string]any{"name": "loose"}).AssertStatus(http.StatusUnprocessableEntity)
	r.client.WithHeader("Precognition", "true").PostJSON(via, map[string]any{"name": "checked"}).AssertStatus(http.StatusNoContent)

	for _, body := range []map[string]any{{"name": "new"}, {"name": "forged", "project_id": r.other.ID}} {
		res := r.client.PostJSON(via, body)
		res.AssertStatus(http.StatusCreated)
		id, err := strconv.ParseInt(decode[api.Created](t, res).Key, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if made := environment(t, r.client, id); made.ProjectID != r.mine.ID {
			t.Errorf("%v was made under project %d", body, made.ProjectID)
		}
	}

	video := testapp.Video{Title: "clip"}
	seed(t, r.client, &video)
	r.client.PostJSON("/admin/api/v1/resources/attachments/records"+through("videos", "attachments", video.ID),
		map[string]any{"name": "still", "attachable_type": "other", "attachable_id": 999}).AssertStatus(http.StatusCreated)
	still, err := model.Query[testapp.Attachment]().WhereEq("name", "still").First(r.client.Context())
	if err != nil || still.AttachableType != "video" || still.AttachableID != video.ID {
		t.Errorf("made %+v: %v", still, err)
	}
}

func TestUpdatingThroughARelationKeepsTheParent(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	via := through("projects", "environments", r.mine.ID)
	save := func(env testapp.Environment, with string) (int, string) {
		path := environments + "/records/" + strconv.FormatInt(env.ID, 10)
		version := get[api.RecordDetail](t, r.client, path[len("/admin/api/v1"):]).Version
		res := r.client.PutJSON(path+with, map[string]any{"name": "renamed", "project_id": r.other.ID, "_version": version})

		return res.Status, res.Body
	}

	if status, body := save(r.elsewhere, via); status != http.StatusNotFound {
		t.Errorf("another parent's record: %d %s", status, body)
	}
	if env := environment(t, r.client, r.elsewhere.ID); env.Name != "elsewhere" {
		t.Errorf("it was saved: %+v", env)
	}
	if status, body := save(r.first, via); status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	if env := environment(t, r.client, r.first.ID); env.Name != "renamed" || env.ProjectID != r.mine.ID {
		t.Errorf("got %+v", env)
	}
}

func TestAHasOneHoldsOne(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	me, err := strconv.ParseInt(signedInKey(t, r.client), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/api/v1/resources/profiles/records" + through("users", "profile", me)

	r.client.PostJSON(path, map[string]any{"bio": "one"}).AssertStatus(http.StatusCreated)
	r.client.PostJSON(path, map[string]any{"bio": "two"}).AssertStatus(http.StatusUnprocessableEntity)
	if n, err := model.Query[testapp.Profile]().Count(r.client.Context()); err != nil || n != 1 {
		t.Errorf("%d profiles: %v", n, err)
	}
}

type nosyUsers struct{ resource.Base[testapp.User] }

// A policy that reads the database, as one that looks up the user's team does.
func (nosyUsers) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.User]{
		ViewAny: func() auth.Ability[testapp.User] {
			return func(ctx context.Context, _ *testapp.User) error {
				_, err := model.Query[testapp.Project]().Count(ctx)

				return err
			}
		},
		View:       func(*testapp.User) auth.Ability[testapp.User] { return everyone() },
		AllRecords: true,
	}
}

// MySQL fixes what a transaction sees at its first read without a lock, so a
// count after such a read would miss a record another request has just made.
func TestTheParentIsLockedBeforeAnythingElseIsRead(t *testing.T) {
	t.Parallel()
	if strings.HasPrefix(testapp.DatabaseURL(), "sqlite") {
		t.Skip("SQLite has one writer at a time and no row locks")
	}

	var mu sync.Mutex
	var queries []string
	client := panelOf(t, []resource.Resource{nosyUsers{}, resource.Of[testapp.Profile]()},
		laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
			o.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
				mu.Lock()
				defer mu.Unlock()
				queries = append(queries, strings.ToLower(q.SQL))
			}
		}))
	me := signedInKey(t, client)
	queries = nil

	client.PostJSON("/admin/api/v1/resources/profiles/records?via="+url.QueryEscape("users/profile/"+me), map[string]any{"bio": "one"}).AssertStatus(http.StatusCreated)
	locked := slices.IndexFunc(queries, func(q string) bool { return strings.Contains(q, "for update") })
	asked := 0
	for i, q := range queries {
		if strings.Contains(q, "projects") {
			asked = i
		}
	}
	if locked < 0 || locked > asked {
		t.Errorf("the parent was locked at %d, after the policy read at %d:\n%s", locked, asked, strings.Join(queries, "\n"))
	}
}

type conditionalEnvironments struct {
	resource.Base[testapp.Environment]
}

// A name is asked for once there's a project.
func (conditionalEnvironments) Form() layout.Node {
	return layout.Stack(
		field.Text("name").Required().VisibleWhen(cond.Not(cond.Empty("project_id"))),
		field.Number("project_id").Required(),
	)
}

func TestAConditionReadsTheParentThePanelFillsIn(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{resource.Of[testapp.Project](), conditionalEnvironments{}})
	project := testapp.Project{TeamID: 1, Name: "mine"}
	seed(t, client, &project)
	via := through("projects", "environments", project.ID)

	client.PostJSON(environments+"/records"+via, map[string]any{}).AssertStatus(http.StatusUnprocessableEntity)
	client.PostJSON(environments+"/records"+via, nil).AssertStatus(http.StatusUnprocessableEntity)
	res := client.PostJSON(environments+"/records"+via, map[string]any{"name": "before"})
	res.AssertStatus(http.StatusCreated)
	key := decode[api.Created](t, res).Key
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if made := environment(t, client, id); made.Name != "before" {
		t.Errorf("made %+v", made)
	}

	version := get[api.RecordDetail](t, client, "/resources/environments/records/"+key).Version
	client.PutJSON(environments+"/records/"+key+via, map[string]any{"name": "after", "_version": version}).AssertOK()
	if saved := environment(t, client, id); saved.Name != "after" {
		t.Errorf("saved %+v", saved)
	}
}

type readOnlyEnvironments struct{ resource.Base[testapp.Project] }

func (readOnlyEnvironments) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("environments").ReadOnly()}
}

type watchedEnvironments struct {
	resource.Base[testapp.Environment]
}

// Nothing here lets an environment be made.
func (watchedEnvironments) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Environment]{
		ViewAny:    everyone,
		View:       func(*testapp.Environment) auth.Ability[testapp.User] { return everyone() },
		AllRecords: true,
	}
}

type closedEnvironments struct {
	resource.Base[testapp.Environment]
}

// Nobody may open the list of environments.
func (closedEnvironments) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Environment]{AllRecords: true}
}

func TestNoTableForWhoMayNotOpenTheResource(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{teamProjects{}, closedEnvironments{}})

	if tables := get[api.Resource](t, client, "/resources/projects").Tables; len(tables) != 0 {
		t.Errorf("got %+v", tables)
	}
}

type namedEnvironment struct {
	model.Model
	ID        int64
	ProjectID int64
	Name      string
}

func (namedEnvironment) TableName() string { return "environments" }

func (namedEnvironment) Named(q *model.Builder[namedEnvironment]) *model.Builder[namedEnvironment] {
	return q.Where("name", "<>", "")
}

type scopedProject struct {
	model.Model
	ID           int64
	TeamID       int64
	Name         string
	Environments []namedEnvironment `model:"has_many,foreign_key=project_id,scope=Named"`
}

func (scopedProject) TableName() string { return "projects" }

func TestAReadOnlyTableCreatesNothing(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		resources []resource.Resource
		path      string
		parent    string
	}{
		"through":   {[]resource.Resource{resource.Of[testapp.Project](), resource.Of[testapp.Deployment]()}, "deployments", "projects/deployments"},
		"ReadOnly":  {[]resource.Resource{readOnlyEnvironments{}, tabbedEnvironments{}}, "environments", "projects/environments"},
		"scope=":    {[]resource.Resource{resource.Of[scopedProject](), resource.Of[namedEnvironment]()}, "named-environments", "scoped-projects/environments"},
		"no create": {[]resource.Resource{resource.Of[testapp.Project](), watchedEnvironments{}}, "environments", "projects/environments"},
	} {
		client := panelOf(t, c.resources)
		project := testapp.Project{TeamID: 1, Name: "mine"}
		seed(t, client, &project)

		res := client.PostJSON("/admin/api/v1/resources/"+c.path+"/records?via="+url.QueryEscape(c.parent+"/"+strconv.FormatInt(project.ID, 10)), map[string]any{"name": "new"})
		if res.Status != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
}

func TestAResourceSaysWhichTablesItHas(t *testing.T) {
	t.Parallel()

	r := relatedPanel(t)
	tables := get[api.Resource](t, r.client, "/resources/projects").Tables
	if len(tables) != 2 {
		t.Fatalf("got %+v", tables)
	}
	want := api.Table{Name: "environments", Label: "Environments", Slug: "environments", Singular: "Environment", Creates: true, Hidden: []string{}, Fixed: []string{"project_id"}, KeyField: "project_id",
		PivotColumns: []api.Column{}, PivotForm: api.Form{Singular: "Environment", Fields: []api.FormField{}, Layout: api.FormNode{Kind: "stack"}}}
	if got := tables[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := tables[1]; got.Name != "deployments" || got.Creates {
		t.Errorf("got %+v", got)
	}
	// The type of a polymorphic parent is filled in too, but isn't its key.
	if clips := get[api.Resource](t, r.client, "/resources/videos").Tables; len(clips) != 2 || clips[0].KeyField != "attachable_id" || clips[1].KeyField != "attachable_id" {
		t.Errorf("got %+v", clips)
	}
	if one := get[api.Resource](t, r.client, "/resources/users").Tables; len(one) != 1 || !one[0].One || one[0].Slug != "profiles" {
		t.Errorf("got %+v", one)
	}
}

type notedVideo struct {
	model.Model
	ID    int64
	Title string
	Memos []testapp.Memo `model:"morph_many,name=owner"`
}

func (notedVideo) TableName() string { return "videos" }

func TestAParentKeyIsWrittenAsTheChildColumnHoldsIt(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{resource.Of[notedVideo](), resource.Of[testapp.Memo]()})
	video := testapp.Video{Title: "clip"}
	seed(t, client, &video)
	path := "/resources/memos/records" + through("noted-videos", "memos", video.ID)

	client.PostJSON("/admin/api/v1"+path, map[string]any{"name": "first"}).AssertStatus(http.StatusCreated)
	memo, err := model.Query[testapp.Memo]().First(client.Context())
	if want := strconv.FormatInt(video.ID, 10); err != nil || memo.OwnerID != want {
		t.Fatalf("owner_id is %q, want %q: %v", memo.OwnerID, want, err)
	}
	if listed := get[api.Records](t, client, path); !slices.Equal(cellNames(listed), []string{"first"}) {
		t.Errorf("listed %v", cellNames(listed))
	}
}

type namedDeployment struct {
	model.Model
	ID            int64
	EnvironmentID int64
	Name          string
	DeletedAt     *time.Time
}

func (namedDeployment) TableName() string { return "deployments" }

// Live reads the table the relationship goes through, as the framework allows.
func (namedDeployment) Live(q *model.Builder[namedDeployment]) *model.Builder[namedDeployment] {
	return q.Where("environments.name", "=", "live")
}

type deployingEnvironment struct {
	model.Model
	ID          int64
	ProjectID   int64
	Name        string
	DeletedAt   *time.Time
	Deployments []namedDeployment `model:"has_many,foreign_key=environment_id"`
}

func (deployingEnvironment) TableName() string { return "environments" }

type liveProject struct {
	model.Model
	ID           int64
	TeamID       int64
	Name         string
	Environments []deployingEnvironment `model:"has_many,foreign_key=project_id"`
	Deployments  []namedDeployment      `model:"has_many_through,through=environments.deployments,scope=Live"`
}

func (liveProject) TableName() string { return "projects" }

func TestAThroughScopeMayReadTheTableItGoesThrough(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{resource.Of[liveProject](), resource.Of[namedDeployment]()})
	project := testapp.Project{TeamID: 1, Name: "mine"}
	seed(t, client, &project)
	for _, name := range []string{"live", "staging"} {
		env := testapp.Environment{ProjectID: project.ID, Name: name}
		seed(t, client, &env)
		seed(t, client, &testapp.Deployment{EnvironmentID: env.ID, Name: "to " + name})
	}

	listed := get[api.Records](t, client, "/resources/named-deployments/records"+through("live-projects", "deployments", project.ID))
	if !slices.Equal(cellNames(listed), []string{"to live"}) {
		t.Errorf("listed %v", cellNames(listed))
	}
}

// FuzzVia reads and writes through whatever a request names as the parent.
func FuzzVia(f *testing.F) {
	now := &current{TB: f}
	client := testapp.New(now, wheelhouse.New(func(cfg *settings) {
		cfg.CanAccess = func(context.Context, *testapp.User) error { return nil }
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{teamProjects{}, tabbedEnvironments{}}
	}), unlimited())
	user := testapp.User{Name: "Ana", Email: "ana@example.com"}
	mine, hidden := testapp.Project{TeamID: 1, Name: "mine"}, testapp.Project{TeamID: 2, Name: "hidden"}
	seed(f, client, &mine, &hidden)
	if err := model.Create(client.Context(), &user); err != nil {
		f.Fatal(err)
	}
	seed(f, client, &testapp.Environment{ProjectID: mine.ID, Name: "seen"}, &testapp.Environment{ProjectID: hidden.ID, Name: "unseen"})
	client = client.ActingAs(&user).WithHeader("Sec-Fetch-Site", "same-origin")

	own, other := strconv.FormatInt(mine.ID, 10), strconv.FormatInt(hidden.ID, 10)
	for _, via := range []string{
		"projects/environments/" + own, "projects/environments/" + other, "projects/environments/" + own + "/../" + other,
		"projects/environments/" + own + " or 1=1", "environments/environments/1", "//", "", "\x00/\xff/\x00",
		"projects/environments/99999999999999999999", "projects/deployments/" + own,
	} {
		f.Add(via)
	}

	f.Fuzz(func(t *testing.T, via string) {
		now.TB = t
		path := environments + "/records?via=" + url.QueryEscape(via)

		res := client.GetJSON(path)
		switch res.Status {
		case http.StatusNotFound, http.StatusForbidden:
		case http.StatusOK:
			if listed := cellNames(decode[api.Records](t, res)); slices.Contains(listed, "unseen") {
				t.Fatalf("%q lists %v", via, listed)
			}
		default:
			t.Fatalf("%q answers %d: %s", via, res.Status, res.Body)
		}

		res = client.PostJSON(path, map[string]any{"name": "made"})
		switch res.Status {
		case http.StatusCreated, http.StatusNotFound, http.StatusForbidden, http.StatusUnprocessableEntity:
		default:
			t.Fatalf("%q creates with %d: %s", via, res.Status, res.Body)
		}
		if under, err := model.Query[testapp.Environment]().WhereEq("project_id", hidden.ID).Count(client.Context()); err != nil || under != 1 {
			t.Fatalf("%q made a record under the hidden project: %d, %v", via, under, err)
		}
	})
}
