package wheelhouse_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/relation"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type linkedMembers struct{ resource.Base[testapp.Member] }

// The member called hidden doesn't exist for the user, and the frozen one
// can't be changed.
func (linkedMembers) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Member]{
		ViewAny: everyone,
		View:    func(*testapp.Member) auth.Ability[testapp.User] { return everyone() },
		Update: func(m *testapp.Member) auth.Ability[testapp.User] {
			return func(context.Context, *testapp.User) error {
				if m.Name == "frozen" {
					return auth.Deny("no")
				}

				return nil
			}
		},
		Scope: func(_ context.Context, q *model.Builder[testapp.Member]) *model.Builder[testapp.Member] {
			return q.Where("name", "<>", "hidden")
		},
	}
}

type linkedRoles struct{ resource.Base[testapp.Role] }

// The role called secret doesn't exist for the user.
func (linkedRoles) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Role]{
		ViewAny: everyone,
		View:    func(*testapp.Role) auth.Ability[testapp.User] { return everyone() },
		Scope: func(_ context.Context, q *model.Builder[testapp.Role]) *model.Builder[testapp.Role] {
			return q.Where("roles.name", "<>", "secret")
		},
	}
}

// levelled asks for the join row's level out of a fixed list.
type levelled struct{ linkedMembers }

func (levelled) Relations() []relation.Relation {
	level := field.Select("level").Options("member", "lead").Labels(map[any]string{"lead": "Leads it"})

	return []relation.Relation{relation.Of("roles").Pivot(level)}
}

type unlinkable struct{ linkedMembers }

func (unlinkable) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("roles").ReadOnly()}
}

type linkSet struct {
	client                       *laraveltest.Client
	ana, hidden, frozen          testapp.Member
	admin, editor, author, secrt testapp.Role
}

func linkPanel(t *testing.T, members resource.Resource) linkSet {
	t.Helper()

	l := linkSet{client: panelOf(t, []resource.Resource{members, linkedRoles{}}, unlimited())}
	l.ana, l.hidden, l.frozen = testapp.Member{Name: "ana"}, testapp.Member{Name: "hidden"}, testapp.Member{Name: "frozen"}
	l.admin, l.editor = testapp.Role{Name: "admin"}, testapp.Role{Name: "editor"}
	l.author, l.secrt = testapp.Role{Name: "author"}, testapp.Role{Name: "secret"}
	seed(t, l.client, &l.ana, &l.hidden, &l.frozen)
	seed(t, l.client, &l.admin, &l.editor, &l.author, &l.secrt)

	return l
}

func relationPath(member int64, relation string) string {
	return "/admin/api/v1/resources/members/records/" + id(member) + "/relations/" + relation
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

type membership struct {
	RoleID int64
	Level  string
}

func held(t *testing.T, client *laraveltest.Client, member int64) []membership {
	t.Helper()

	rows, err := db.Table("member_role").Select("role_id", "level").Where("member_id", "=", member).OrderBy("role_id").Get[membership](client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func linkRow(t *testing.T, client *laraveltest.Client, member, role int64, level string) {
	t.Helper()

	if err := db.Table("member_role").Insert(client.Context(), db.Values{"member_id": member, "role_id": role, "level": level}); err != nil {
		t.Fatal(err)
	}
}

func keys(values ...string) map[string]any { return map[string]any{"keys": values} }

func TestAttachingLinksOnlyWhatTheUserSees(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, linkedMembers{})
	attach := relationPath(l.ana.ID, "roles") + "/attach"

	many := make([]string, 101)
	for i := range many {
		many[i] = strconv.Itoa(i + 1)
	}
	for name, asked := range map[string][]string{
		"a hidden record":     {id(l.secrt.ID)},
		"one among others":    {id(l.admin.ID), id(l.secrt.ID)},
		"an unknown record":   {"999"},
		"no key":              {},
		"text":                {"x"},
		"more than a request": many,
	} {
		l.client.PostJSON(attach, keys(asked...)).AssertStatus(http.StatusUnprocessableEntity)
		if rows := held(t, l.client, l.ana.ID); len(rows) != 0 {
			t.Fatalf("%s linked %v", name, rows)
		}
	}

	// One key written twice over is one link.
	l.client.PostJSON(attach, keys(id(l.admin.ID), "0"+id(l.admin.ID), id(l.admin.ID))).AssertStatus(http.StatusNoContent)
	l.client.PostJSON(attach, keys(id(l.admin.ID), id(l.editor.ID))).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); len(rows) != 2 || rows[0].RoleID != l.admin.ID || rows[0].Level != "member" || rows[1].RoleID != l.editor.ID {
		t.Errorf("linked %v", rows)
	}
}

type memberEnvironments struct {
	model.Model
	ID           int64
	Name         string
	Environments []testapp.Environment `model:"belongs_to_many,table=member_role,parent_column=member_id,related_column=role_id"`
}

func (memberEnvironments) TableName() string { return "members" }

// A join table with nothing of its own gets a table only when it is named.
type environmentLinks struct {
	resource.Base[memberEnvironments]
}

func (environmentLinks) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("environments")}
}

func TestATrashedRecordCantBeAttached(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{environmentLinks{}, resource.Of[testapp.Environment]()})
	ana := testapp.Member{Name: "ana"}
	project := testapp.Project{TeamID: 1, Name: "mine"}
	seed(t, client, &ana)
	seed(t, client, &project)
	env := testapp.Environment{ProjectID: project.ID, Name: "gone"}
	seed(t, client, &env)
	if err := model.Delete(client.Context(), &env); err != nil {
		t.Fatal(err)
	}

	path := "/admin/api/v1/resources/member-environments/records/" + id(ana.ID) + "/relations/environments/attach"
	client.PostJSON(path, keys(id(env.ID))).AssertStatus(http.StatusUnprocessableEntity)
	if rows := held(t, client, ana.ID); len(rows) != 0 {
		t.Errorf("linked %v", rows)
	}
}

func TestLinkingNeedsUpdateOnTheParent(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, linkedMembers{})
	linkRow(t, l.client, l.frozen.ID, l.admin.ID, "member")
	linkRow(t, l.client, l.hidden.ID, l.admin.ID, "member")
	asks := func(path string, admin int64) map[string]int {
		return map[string]int{
			"attach":  l.client.PostJSON(path+"/attach", keys(id(l.editor.ID))).Status,
			"detach":  l.client.PostJSON(path+"/detach", keys(id(admin))).Status,
			"edit":    l.client.PatchJSON(path+"/links/"+id(admin), map[string]any{"values": map[string]any{"level": "lead"}}).Status,
			"values":  l.client.GetJSON(path + "/links/" + id(admin)).Status,
			"options": l.client.GetJSON(path + "/options").Status,
		}
	}
	for name, tt := range map[string]struct {
		path string
		want int
	}{
		"a parent the user can't change": {relationPath(l.frozen.ID, "roles"), http.StatusForbidden},
		"a parent the user can't see":    {relationPath(l.hidden.ID, "roles"), http.StatusNotFound},
		"a parent that isn't there":      {relationPath(999, "roles"), http.StatusNotFound},
		"a relationship without a table": {relationPath(l.ana.ID, "nope"), http.StatusNotFound},
	} {
		for ask, status := range asks(tt.path, l.admin.ID) {
			if status != tt.want {
				t.Errorf("%s: %s answers %d, want %d", name, ask, status, tt.want)
			}
		}
	}
	for _, member := range []testapp.Member{l.frozen, l.hidden} {
		if rows := held(t, l.client, member.ID); len(rows) != 1 || rows[0].Level != "member" {
			t.Errorf("%s now holds %v", member.Name, rows)
		}
	}

	read := linkPanel(t, unlinkable{})
	path := relationPath(read.ana.ID, "roles")
	read.client.PostJSON(path+"/attach", keys(id(read.admin.ID))).AssertStatus(http.StatusNotFound)
	read.client.PostJSON(path+"/detach", keys(id(read.admin.ID))).AssertStatus(http.StatusNotFound)
	read.client.GetJSON(path + "/options").AssertStatus(http.StatusNotFound)
}

func TestDetachingTouchesOnlyWhatTheUserSees(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, linkedMembers{})
	for _, role := range []testapp.Role{l.admin, l.editor, l.secrt} {
		linkRow(t, l.client, l.ana.ID, role.ID, "member")
	}
	detach := relationPath(l.ana.ID, "roles") + "/detach"

	l.client.PostJSON(detach, keys()).AssertStatus(http.StatusUnprocessableEntity)
	l.client.PostJSON(detach, keys(id(l.admin.ID), id(l.secrt.ID), id(l.author.ID), "x")).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); len(rows) != 2 || rows[0].RoleID != l.editor.ID || rows[1].RoleID != l.secrt.ID {
		t.Errorf("still holds %v", rows)
	}
}

func TestJoinRowValuesAreChecked(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, levelled{})
	path := relationPath(l.ana.ID, "roles")

	res := l.client.PostJSON(path+"/attach", map[string]any{"keys": []string{id(l.admin.ID)}, "values": map[string]any{"level": "owner"}})
	res.AssertStatus(http.StatusUnprocessableEntity)
	if errors := decode[struct{ Errors map[string][]string }](t, res).Errors; len(errors["level"]) == 0 {
		t.Errorf("got %s", res.Body)
	}
	if rows := held(t, l.client, l.ana.ID); len(rows) != 0 {
		t.Fatalf("linked %v", rows)
	}

	// Only what the form declares is written.
	l.client.PostJSON(path+"/attach", map[string]any{
		"keys":   []string{id(l.admin.ID)},
		"values": map[string]any{"level": "lead", "member_id": l.hidden.ID, "role_id": l.secrt.ID, "created_at": "2001-01-01T00:00:00Z"},
	}).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); !slices.Equal(rows, []membership{{l.admin.ID, "lead"}}) {
		t.Fatalf("linked %v", rows)
	}
	listed := get[api.Records](t, l.client, "/resources/roles/records"+through("members", "roles", l.ana.ID))
	if len(listed.Data) != 1 || listed.Data[0].Cells["pivot.level"].Value == nil || *listed.Data[0].Cells["pivot.level"].Value != "lead" || listed.Data[0].Cells["pivot.level"].Label != "Leads it" {
		t.Errorf("listed %+v", listed.Data)
	}

	edit := path + "/links/" + id(l.admin.ID)
	if got := get[api.LinkValues](t, l.client, "/resources/members/records/"+id(l.ana.ID)+"/relations/roles/links/"+id(l.admin.ID)); got.Title != "admin" || got.Values["level"].Value == nil || *got.Values["level"].Value != "lead" {
		t.Errorf("got %+v", got)
	}
	l.client.PatchJSON(edit, map[string]any{"values": map[string]any{"level": "owner"}}).AssertStatus(http.StatusUnprocessableEntity)
	l.client.PatchJSON(edit, map[string]any{"values": map[string]any{}}).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); !slices.Equal(rows, []membership{{l.admin.ID, "lead"}}) {
		t.Fatalf("now %v", rows)
	}
	l.client.PatchJSON(edit, map[string]any{"values": map[string]any{"level": "member", "role_id": l.editor.ID}}).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); !slices.Equal(rows, []membership{{l.admin.ID, "member"}}) {
		t.Fatalf("now %v", rows)
	}

	linkRow(t, l.client, l.ana.ID, l.secrt.ID, "member")
	for name, role := range map[string]int64{"unlinked": l.editor.ID, "hidden": l.secrt.ID} {
		other := path + "/links/" + id(role)
		if res := l.client.PatchJSON(other, map[string]any{"values": map[string]any{"level": "lead"}}); res.Status != http.StatusNotFound {
			t.Errorf("editing a %s link answers %d", name, res.Status)
		}
		l.client.GetJSON(other).AssertStatus(http.StatusNotFound)
	}
	if rows := held(t, l.client, l.ana.ID); len(rows) != 2 || rows[1].Level != "member" {
		t.Errorf("now %v", rows)
	}
}

func TestATableDescribesItsJoinRows(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, levelled{})
	tables := get[api.Resource](t, l.client, "/resources/members").Tables
	if len(tables) != 1 || !tables[0].Links {
		t.Fatalf("got %+v", tables)
	}
	columns, form := tables[0].PivotColumns, tables[0].PivotForm
	if len(columns) != 1 || columns[0].Name != "pivot.level" || columns[0].Label != "Level" {
		t.Errorf("columns: %+v", columns)
	}
	if len(form.Fields) != 1 || form.Fields[0].Name != "level" || form.Fields[0].Kind != "select" || len(form.Fields[0].Options) != 2 {
		t.Errorf("form: %+v", form)
	}
}

// A relationship with a scope links only what it would then list.
func TestAttachingThroughAScopeKeepsToIt(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, linkedMembers{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "member")
	path := relationPath(l.ana.ID, "leads")

	for name, body := range map[string]map[string]any{
		"one linked outside the scope":       {"keys": []string{id(l.admin.ID)}, "values": map[string]any{"level": "lead"}},
		"one the scope would then leave out": keys(id(l.editor.ID)),
	} {
		l.client.PostJSON(path+"/attach", body).AssertStatus(http.StatusUnprocessableEntity)
		if rows := held(t, l.client, l.ana.ID); !slices.Equal(rows, []membership{{l.admin.ID, "member"}}) {
			t.Fatalf("%s: now %v", name, rows)
		}
	}
	l.client.PostJSON(path+"/attach", map[string]any{"keys": []string{id(l.editor.ID)}, "values": map[string]any{"level": "lead"}}).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); !slices.Equal(rows, []membership{{l.admin.ID, "member"}, {l.editor.ID, "lead"}}) {
		t.Errorf("now %v", rows)
	}
	// Nor does detaching reach what the scope leaves out.
	l.client.PostJSON(path+"/detach", keys(id(l.admin.ID))).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); len(rows) != 2 {
		t.Errorf("now %v", rows)
	}
}

type grantedRole struct {
	testapp.Role
	Join testapp.Membership `model:"join"`
}

func (grantedRole) Granted(q *model.Builder[testapp.Role]) *model.Builder[testapp.Role] {
	return q.Where("member_grants.level", "=", "lead")
}

type grantingMember struct {
	model.Model
	ID    int64
	Name  string
	Roles []grantedRole `model:"belongs_to_many,table=member_grants,parent_column=member_id,related_column=role_id,scope=Granted"`
}

func (grantingMember) TableName() string { return "members" }

// Without a unique index, nothing else would stop a second row.
func TestAScopedAttachRepeatsNoJoinRow(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{resource.Of[grantingMember](), linkedRoles{}})
	ana, admin := testapp.Member{Name: "ana"}, testapp.Role{Name: "admin"}
	seed(t, client, &ana)
	seed(t, client, &admin)
	if err := db.Table("member_grants").Insert(client.Context(), db.Values{"member_id": ana.ID, "role_id": admin.ID}); err != nil {
		t.Fatal(err)
	}

	path := "/admin/api/v1/resources/granting-members/records/" + id(ana.ID) + "/relations/roles/attach"
	client.PostJSON(path, map[string]any{"keys": []string{id(admin.ID)}, "values": map[string]any{"level": "lead"}}).
		AssertStatus(http.StatusUnprocessableEntity)
	if n, err := db.Table("member_grants").Where("member_id", "=", ana.ID).Count(client.Context()); err != nil || n != 1 {
		t.Errorf("%d join rows: %v", n, err)
	}
}

func choices(options api.Options) []string {
	var out []string
	for _, o := range options.Options {
		out = append(out, o.Label)
	}

	return out
}

func TestAttachOptionsLeaveOutTheLinked(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, linkedMembers{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "member")
	linkRow(t, l.client, l.frozen.ID, l.editor.ID, "member")
	path := "/resources/members/records/" + id(l.ana.ID) + "/relations/roles/options"

	if got := choices(get[api.Options](t, l.client, path)); !slices.Equal(got, []string{"author", "editor"}) {
		t.Errorf("offers %v", got)
	}
	if got := choices(get[api.Options](t, l.client, path+"?search=edit")); !slices.Equal(got, []string{"editor"}) {
		t.Errorf("finds %v", got)
	}
	// What a scope leaves out of the table is linked all the same.
	leads := "/resources/members/records/" + id(l.ana.ID) + "/relations/leads/options"
	if got := choices(get[api.Options](t, l.client, leads)); !slices.Equal(got, []string{"author", "editor"}) {
		t.Errorf("offers %v", got)
	}
}

// Linked records are left out by the query, not off the page it returns.
func TestAFullPageOfLinkedRecordsHidesNoOther(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, linkedMembers{})
	for i := range 25 {
		role := testapp.Role{Name: fmt.Sprintf("a%02d", i)}
		seed(t, l.client, &role)
		linkRow(t, l.client, l.ana.ID, role.ID, "member")
	}
	path := "/resources/members/records/" + id(l.ana.ID) + "/relations/roles/options"

	if got := choices(get[api.Options](t, l.client, path)); !slices.Equal(got, []string{"admin", "author", "editor"}) {
		t.Errorf("offers %v", got)
	}
}

// A role with nothing to search but its key.
type numberedRole struct {
	model.Model
	ID int64
}

func (numberedRole) TableName() string { return "roles" }

type numberingMember struct {
	model.Model
	ID    int64
	Name  string
	Roles []numberedRole `model:"belongs_to_many,table=member_role,parent_column=member_id,related_column=role_id"`
}

func (numberingMember) TableName() string { return "members" }

type numberedLinks struct{ resource.Base[numberingMember] }

func (numberedLinks) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("roles")}
}

func TestAnOptionFoundByItsKeyIsLeftOutOnceLinked(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{numberedLinks{}, resource.Of[numberedRole]()})
	ana := testapp.Member{Name: "ana"}
	admin, editor := testapp.Role{Name: "admin"}, testapp.Role{Name: "editor"}
	seed(t, client, &ana)
	seed(t, client, &admin, &editor)
	linkRow(t, client, ana.ID, admin.ID, "member")
	path := "/resources/numbering-members/records/" + id(ana.ID) + "/relations/roles/options?search="

	if got := choices(get[api.Options](t, client, path+id(admin.ID))); got != nil {
		t.Errorf("offers %v", got)
	}
	if got := choices(get[api.Options](t, client, path+id(editor.ID))); !slices.Equal(got, []string{id(editor.ID)}) {
		t.Errorf("offers %v", got)
	}
}

type makingRoles struct{ linkedRoles }

func (makingRoles) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Role]{
		ViewAny: everyone,
		View:    func(*testapp.Role) auth.Ability[testapp.User] { return everyone() },
		Create:  everyone,
		Scope: func(_ context.Context, q *model.Builder[testapp.Role]) *model.Builder[testapp.Role] {
			return q.Where("roles.name", "<>", "secret")
		},
	}
}

// annotated asks for a note, which a new record's dialog has no place for.
type annotated struct{ linkedMembers }

func (annotated) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("roles").Pivot(field.Text("level").Required())}
}

func TestNewUnderAManyToManyCreatesAndLinks(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{linkedMembers{}, makingRoles{}}, unlimited())
	ana, hidden, frozen := testapp.Member{Name: "ana"}, testapp.Member{Name: "hidden"}, testapp.Member{Name: "frozen"}
	seed(t, client, &ana, &hidden, &frozen)
	under := func(member int64) string {
		return "/admin/api/v1/resources/roles/records?via=members/roles/" + id(member)
	}
	roles := func() int {
		n, err := db.Table("roles").Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}

		return n
	}

	if tables := get[api.Resource](t, client, "/resources/members").Tables; !tables[0].Creates {
		t.Errorf("got %+v", tables[0])
	}
	client.PostJSON(under(ana.ID), map[string]any{"name": "new"}).AssertStatus(http.StatusCreated)
	if got := held(t, client, ana.ID); len(got) != 1 || got[0].Level != "member" || roles() != 1 {
		t.Fatalf("holds %v of %d roles", got, roles())
	}

	client.PostJSON(under(frozen.ID), map[string]any{"name": "other"}).AssertStatus(http.StatusForbidden)
	// Refused before its values are looked at.
	client.PostJSON(under(frozen.ID), map[string]any{}).AssertStatus(http.StatusForbidden)
	client.PostJSON(under(hidden.ID), map[string]any{"name": "other"}).AssertStatus(http.StatusNotFound)
	// A role the user couldn't see is neither made nor linked.
	client.PostJSON(under(ana.ID), map[string]any{"name": "secret"}).AssertStatus(http.StatusForbidden)
	if n := roles(); n != 1 {
		t.Errorf("%d roles", n)
	}
	for _, member := range []int64{hidden.ID, frozen.ID} {
		if got := held(t, client, member); len(got) != 0 {
			t.Errorf("member %d holds %v", member, got)
		}
	}
}

func TestNoNewWhereALinkNeedsMoreThanTheRecord(t *testing.T) {
	t.Parallel()

	for name, members := range map[string]resource.Resource{"a required note": annotated{}, "read only": unlinkable{}} {
		client := panelOf(t, []resource.Resource{members, makingRoles{}}, unlimited())
		ana := testapp.Member{Name: "ana"}
		seed(t, client, &ana)
		tables := get[api.Resource](t, client, "/resources/members").Tables
		if len(tables) != 1 || tables[0].Creates {
			t.Errorf("%s: got %+v", name, tables)
		}
		client.PostJSON("/admin/api/v1/resources/roles/records?via=members/roles/"+id(ana.ID), map[string]any{"name": "new"}).
			AssertStatus(http.StatusForbidden)
	}
}
