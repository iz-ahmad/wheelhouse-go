package wheelhouse_test

import (
	"net/http"
	"slices"
	"testing"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/relation"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestAttachingAgainKeepsWhatTheLinkHolds(t *testing.T) {
	t.Parallel()

	l := linkPanel(t, levelled{})
	linkRow(t, l.client, l.ana.ID, l.admin.ID, "lead")

	l.client.PostJSON(relationPath(l.ana.ID, "roles")+"/attach", map[string]any{
		"keys": []string{id(l.admin.ID), id(l.editor.ID)}, "values": map[string]any{"level": "member"},
	}).AssertStatus(http.StatusNoContent)
	if rows := held(t, l.client, l.ana.ID); !slices.Equal(rows, []membership{{l.admin.ID, "lead"}, {l.editor.ID, "member"}}) {
		t.Errorf("now %v", rows)
	}
}

type leadingMembers struct {
	resource.Base[grantingMember]
}

func (leadingMembers) Relations() []relation.Relation {
	return []relation.Relation{relation.Of("roles").Pivot(field.Select("level").Options("member", "lead"))}
}

// The same role, once in the scope and once outside it.
func TestAScopedTableShowsTheRowInItsScope(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{leadingMembers{}, linkedRoles{}})
	ana, admin := testapp.Member{Name: "ana"}, testapp.Role{Name: "admin"}
	seed(t, client, &ana)
	seed(t, client, &admin)
	for _, level := range []string{"lead", "member"} {
		if err := db.Table("member_grants").Insert(client.Context(), db.Values{"member_id": ana.ID, "role_id": admin.ID, "level": level}); err != nil {
			t.Fatal(err)
		}
	}
	parent := "/resources/granting-members/records/" + id(ana.ID) + "/relations/roles"

	list := get[api.Records](t, client, "/resources/roles/records"+through("granting-members", "roles", ana.ID))
	if len(list.Data) != 1 {
		t.Fatalf("%d rows", len(list.Data))
	}
	if level := list.Data[0].Cells["pivot.level"]; level.Value == nil || *level.Value != "lead" {
		t.Errorf("the table shows %+v", level)
	}
	link := get[api.LinkValues](t, client, parent+"/links/"+id(admin.ID))
	if level := link.Values["level"]; level.Value == nil || *level.Value != "lead" {
		t.Errorf("the dialog shows %+v", level)
	}
}
