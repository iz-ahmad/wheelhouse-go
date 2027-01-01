package relation_test

import (
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/relation"
)

func TestARelationIsWhatItWasGiven(t *testing.T) {
	t.Parallel()

	plain := relation.Of("comments")
	changed := plain.Label("Replies").ReadOnly().Pivot(field.Text("note"))

	if got := plain.Spec(); got.Name != "comments" || got.Label != "" || got.ReadOnly || got.Pivot != nil {
		t.Errorf("a changed copy changed the original: %+v", got)
	}
	got := changed.Spec()
	if got.Name != "comments" || got.Label != "Replies" || !got.ReadOnly || len(got.Pivot) != 1 || got.Pivot[0].Name != "note" {
		t.Errorf("got %+v", got)
	}
	got.Pivot[0].Name = "other"
	if changed.Spec().Pivot[0].Name != "note" {
		t.Error("the caller of Spec could change the relation")
	}
}
