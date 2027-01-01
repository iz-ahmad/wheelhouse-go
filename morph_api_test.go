package wheelhouse_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestAMorphFieldIsDescribedAndOffersOneType(t *testing.T) {
	t.Parallel()

	client := panelOf(t, []resource.Resource{resource.Of[testapp.Attachment](), resource.Of[testapp.Video](), resource.Of[testapp.Deployment]()}, unlimited())
	clip := testapp.Video{Title: "clip"}
	seed(t, client, &clip)

	form := get[api.Form](t, client, "/resources/attachments/form")
	at := slices.IndexFunc(form.Fields, func(f api.FormField) bool { return f.Name == "attachable" })
	if at < 0 {
		t.Fatalf("got %+v", form.Fields)
	}
	if want := []api.Choice{{Value: "videos", Label: "Video"}, {Value: "deployments", Label: "Deployment"}}; form.Fields[at].Kind != "morph_to" || !slices.Equal(form.Fields[at].Types, want) {
		t.Errorf("got %+v", form.Fields[at])
	}

	got := choices(get[api.Options](t, client, "/resources/attachments/options/attachable?type=videos&search=cli"))
	if !slices.Equal(got, []string{"clip"}) {
		t.Errorf("offers %v", got)
	}
	for name, path := range map[string]string{
		"no type":         "/admin/api/v1/resources/attachments/options/attachable",
		"an unknown type": "/admin/api/v1/resources/attachments/options/attachable?type=users",
	} {
		if res := client.GetJSON(path); res.Status != http.StatusNotFound {
			t.Errorf("%s: answers %d", name, res.Status)
		}
	}
}
