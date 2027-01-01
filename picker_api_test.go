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
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type pickingMembers struct{ linkedMembers }

func (pickingMembers) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.BelongsToMany("roles"))
}

func memberPath(id int64) string {
	return "/admin/api/v1/resources/members/records/" + strconv.FormatInt(id, 10)
}

// save puts the inputs on the record as it was last read.
func save(t *testing.T, l linkSet, record int64, inputs map[string]any) int {
	t.Helper()

	read := get[api.RecordDetail](t, l.client, "/resources/members/records/"+id(record))
	inputs["_version"] = read.Version

	return l.client.PutJSON(memberPath(record), inputs).Status
}

func roleIDs(t *testing.T, l linkSet, record int64) []int64 {
	t.Helper()

	var out []int64
	for _, row := range held(t, l.client, record) {
		out = append(out, row.RoleID)
	}

	return out
}

func TestASavedPickerKeepsTheHiddenLinks(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, pickingMembers{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "lead")
	linkRow(t, l.client, l.ana.ID, l.secrt.ID, "member")

	read := get[api.RecordDetail](t, l.client, "/resources/members/records/"+id(l.ana.ID)).Values["roles"]
	if !slices.Equal(read.Values, []string{id(l.admin.ID)}) || len(read.Options) != 1 || read.Options[0].Label != "admin" || read.Over {
		t.Fatalf("got %+v", read)
	}
	if got := choices(get[api.Options](t, l.client, "/resources/members/options/roles")); !slices.Equal(got, []string{"admin", "author", "editor"}) {
		t.Errorf("offers %v", got)
	}

	for name, tt := range map[string]struct {
		inputs map[string]any
		want   []int64
	}{
		"one kept keeps its row": {map[string]any{"name": "ana", "roles": []string{id(l.admin.ID)}}, []int64{l.admin.ID, l.secrt.ID}},
		"left out":               {map[string]any{"name": "ana"}, []int64{l.admin.ID, l.secrt.ID}},
		"null":                   {map[string]any{"name": "ana", "roles": nil}, []int64{l.admin.ID, l.secrt.ID}},
	} {
		if status := save(t, l, l.ana.ID, tt.inputs); status != http.StatusOK {
			t.Fatalf("%s: answers %d", name, status)
		}
		if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, tt.want) {
			t.Fatalf("%s: holds %v", name, got)
		}
		if rows := held(t, l.client, l.ana.ID); rows[0].Level != "lead" {
			t.Fatalf("%s: %v", name, rows)
		}
	}

	// An edit of one field in the list leaves the links alone.
	l.client.PatchJSON(memberPath(l.ana.ID), map[string]any{
		"field": "name", "values": map[string]any{"name": "anna"}, "was": map[string]any{"name": "ana"},
	}).AssertOK()
	l.client.PatchJSON(memberPath(l.ana.ID), map[string]any{
		"field": "roles", "values": map[string]any{"roles": ""}, "was": map[string]any{"roles": ""},
	}).AssertStatus(http.StatusNotFound)
	if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, []int64{l.admin.ID, l.secrt.ID}) {
		t.Fatalf("holds %v", got)
	}

	if status := save(t, l, l.ana.ID, map[string]any{"name": "ana", "roles": []string{id(l.editor.ID)}}); status != http.StatusOK {
		t.Fatalf("answers %d", status)
	}
	if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, []int64{l.editor.ID, l.secrt.ID}) {
		t.Fatalf("holds %v", got)
	}
	if status := save(t, l, l.ana.ID, map[string]any{"name": "ana", "roles": []string{}}); status != http.StatusOK {
		t.Fatalf("answers %d", status)
	}
	if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, []int64{l.secrt.ID}) {
		t.Errorf("holds %v", got)
	}
}

type requiredRoles struct{ linkedMembers }

func (requiredRoles) Policy() policy.Policy {
	return policy.For[testapp.User, testapp.Member]{
		ViewAny:    everyone,
		View:       func(*testapp.Member) auth.Ability[testapp.User] { return everyone() },
		Create:     everyone,
		Update:     func(*testapp.Member) auth.Ability[testapp.User] { return everyone() },
		AllRecords: true,
	}
}

func (requiredRoles) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.BelongsToMany("roles").Required())
}

func TestAPickerRefusesWhatCantBePicked(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, requiredRoles{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "member")
	many := make([]string, 101)
	for i := range many {
		many[i] = id(l.admin.ID)
	}
	for name, roles := range map[string]any{
		"a hidden record":    []string{id(l.admin.ID), id(l.secrt.ID)},
		"an unknown record":  []string{"999"},
		"text":               []string{"x"},
		"an empty item":      []string{""},
		"not a list":         id(l.editor.ID),
		"too many":           many,
		"none, but required": []string{},
	} {
		read := get[api.RecordDetail](t, l.client, "/resources/members/records/"+id(l.ana.ID))
		res := l.client.PutJSON(memberPath(l.ana.ID), map[string]any{"name": "changed", "roles": roles, "_version": read.Version})
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s answers %d: %s", name, res.Status, res.Body)
		}
		if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, []int64{l.admin.ID}) {
			t.Fatalf("%s: holds %v", name, got)
		}
	}
	if read := get[api.RecordDetail](t, l.client, "/resources/members/records/"+id(l.ana.ID)); read.Title != "ana" {
		t.Errorf("renamed to %q", read.Title)
	}
	l.client.PostJSON("/admin/api/v1/resources/members/records", map[string]any{"name": "new"}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestAKeySentTwiceCountsOnce(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, pickingMembers{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "member")
	linkRow(t, l.client, l.ana.ID, l.editor.ID, "member")

	if status := save(t, l, l.ana.ID, map[string]any{"name": "ana", "roles": []string{id(l.admin.ID), id(l.admin.ID)}}); status != http.StatusOK {
		t.Fatalf("answers %d", status)
	}
	if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, []int64{l.admin.ID}) {
		t.Errorf("holds %v", got)
	}
}

// A required list left out of a save stays as it is.
func TestARequiredPickerMayBeLeftOutOfASave(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, requiredRoles{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "member")

	if status := save(t, l, l.ana.ID, map[string]any{"name": "anna"}); status != http.StatusOK {
		t.Fatalf("answers %d", status)
	}
	if got := roleIDs(t, l, l.ana.ID); !slices.Equal(got, []int64{l.admin.ID}) {
		t.Errorf("holds %v", got)
	}
}

type hidingMembers struct{ linkedMembers }

// The name's rule runs after the list's, and hides the role it took.
func (hidingMembers) Form() layout.Node {
	return layout.Stack(field.BelongsToMany("roles"), field.Text("name").Rules(hiding{}))
}

type hiding struct{}

func (hiding) Validate(ctx context.Context, _ validation.Field) error {
	_, err := db.Table("roles").Where("name", "=", "editor").Update(ctx, db.Values{"name": "secret"})

	return err
}

func TestARecordHiddenSinceItWasCheckedIsNotAttached(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, hidingMembers{})
	status := save(t, l, l.ana.ID, map[string]any{"name": "anna", "roles": []string{id(l.editor.ID)}})
	if got := roleIDs(t, l, l.ana.ID); status != http.StatusUnprocessableEntity || len(got) != 0 {
		t.Errorf("answers %d, holds %v", status, got)
	}
}

type pickingEnvironments struct {
	resource.Base[memberEnvironments]
}

func (pickingEnvironments) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.BelongsToMany("environments"))
}

func TestAPickerRefusesATrashedRecord(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{pickingEnvironments{}, resource.Of[testapp.Environment]()})
	project := testapp.Project{TeamID: 1, Name: "mine"}
	seed(t, client, &project)
	env := testapp.Environment{ProjectID: project.ID, Name: "gone"}
	seed(t, client, &env)
	if err := model.Delete(client.Context(), &env); err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/admin/api/v1/resources/member-environments/records", map[string]any{"name": "ana", "environments": []string{id(env.ID)}}).
		AssertStatus(http.StatusUnprocessableEntity)
}

func TestTheVersionCoversTheLinks(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, pickingMembers{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "member")
	read := get[api.RecordDetail](t, l.client, "/resources/members/records/"+id(l.ana.ID))

	linkRow(t, l.client, l.ana.ID, l.editor.ID, "member")
	res := l.client.PutJSON(memberPath(l.ana.ID), map[string]any{"name": "ana", "roles": []string{id(l.admin.ID)}, "_version": read.Version})
	res.AssertStatus(http.StatusConflict)
	if current := decode[api.Conflict](t, res).Current.Values["roles"].Values; !slices.Equal(current, []string{id(l.admin.ID), id(l.editor.ID)}) {
		t.Errorf("got %v", current)
	}
	if got := roleIDs(t, l, l.ana.ID); len(got) != 2 {
		t.Errorf("holds %v", got)
	}
}

type seatingMember struct {
	model.Model
	ID    int64
	Name  string
	Seats []testapp.Role `model:"belongs_to_many,table=seats,parent_column=member_id,related_column=role_id"`
}

func (seatingMember) TableName() string { return "members" }

type seatingMembers struct{ resource.Base[seatingMember] }

func (seatingMembers) Form() layout.Node {
	return layout.Stack(field.Text("name").Required(), field.BelongsToMany("seats"))
}

func TestCreatingAttachesInTheSameTransaction(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{seatingMembers{}, linkedRoles{}})
	admin := testapp.Role{Name: "admin"}
	seed(t, client, &admin)
	records := "/admin/api/v1/resources/seating-members/records"
	count := func(table string) int {
		n, err := db.Table(table).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}

		return n
	}

	client.PostJSON(records, map[string]any{"name": "first", "seats": []string{id(admin.ID)}}).AssertStatus(http.StatusCreated)
	if count("members") != 1 || count("seats") != 1 {
		t.Fatalf("%d members, %d seats", count("members"), count("seats"))
	}
	// The role is taken, which the database only says as the seat is written.
	client.PostJSON(records, map[string]any{"name": "second", "seats": []string{id(admin.ID)}}).AssertStatus(http.StatusUnprocessableEntity)
	if count("members") != 1 || count("seats") != 1 {
		t.Errorf("%d members, %d seats", count("members"), count("seats"))
	}
}

func TestTooManyLinksAreReadOnly(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, pickingMembers{})
	for i := range 101 {
		role := testapp.Role{Name: fmt.Sprintf("r%03d", i)}
		seed(t, l.client, &role)
		linkRow(t, l.client, l.ana.ID, role.ID, "member")
	}
	read := get[api.RecordDetail](t, l.client, "/resources/members/records/"+id(l.ana.ID)).Values["roles"]
	if !read.Over || len(read.Values) != 100 || len(read.Options) != 100 {
		t.Fatalf("over %v with %d values", read.Over, len(read.Values))
	}

	for _, roles := range [][]string{{}, {id(l.admin.ID)}} {
		if status := save(t, l, l.ana.ID, map[string]any{"name": "ana", "roles": roles}); status != http.StatusOK {
			t.Fatalf("answers %d", status)
		}
		if got := roleIDs(t, l, l.ana.ID); len(got) != 101 {
			t.Fatalf("holds %d", len(got))
		}
	}
}

func TestAPickerNamesWhereToCreate(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		roles resource.Resource
		want  string
	}{
		"may create":     {makingRoles{}, "roles"},
		"may not create": {linkedRoles{}, ""},
	} {
		client := panelOf(t, []resource.Resource{pickingMembers{}, tt.roles}, unlimited())
		for _, f := range get[api.Form](t, client, "/resources/members/form").Fields {
			want := tt.want
			if f.Name != "roles" {
				want = ""
			}
			if f.Create != want {
				t.Errorf("%s: %s creates %q, want %q", name, f.Name, f.Create, want)
			}
		}
	}
}
