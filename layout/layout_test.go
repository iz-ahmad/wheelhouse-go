package layout_test

import (
	"strconv"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/layout"
)

// Written as name:kind, so that a whole tree compares as text.
func written(n spec.Node) string {
	if n.Field != nil {
		return n.Field.Name + ":" + string(n.Field.Kind)
	}
	out := n.Kind
	if n.Title != "" {
		out += " " + n.Title
	}
	if n.Columns != 0 {
		out += " " + strconv.Itoa(n.Columns)
	}
	out += "("
	for i, child := range n.Children {
		if i > 0 {
			out += " "
		}
		out += written(child)
	}

	return out + ")"
}

func TestAFormIsATree(t *testing.T) {
	t.Parallel()

	form := layout.Tabs(
		layout.Tab("General", layout.Grid(2,
			field.Text("name").Required().Max(160),
			field.BelongsTo("category").Required(),
			field.Select("status").Options("live"),
		)),
		layout.Tab("Contact", field.Text("phone").VisibleWhen(cond.Eq("status", "live"))),
	)

	want := "tabs(tab General(grid 2(name:text category:belongs_to status:select)) tab Contact(phone:text))"
	if got := written(form.Node()); got != want {
		t.Errorf("got %s", got)
	}
}

func TestAStackHoldsSectionsAndASideCard(t *testing.T) {
	t.Parallel()

	form := layout.Stack(
		layout.Section("Details", field.Text("name")),
		nil,
		layout.Side(field.Toggle("active")),
	)

	want := "stack(section Details(name:text) side(active:toggle))"
	if got := written(form.Node()); got != want {
		t.Errorf("got %s", got)
	}
}

func TestANodeIsACopy(t *testing.T) {
	t.Parallel()

	form := layout.Stack(field.Text("name"))
	got := form.Node()
	got.Children[0].Field.Name = "changed"
	got.Children = append(got.Children, spec.Node{})

	if again := written(form.Node()); again != "stack(name:text)" {
		t.Errorf("got %s", again)
	}
}
