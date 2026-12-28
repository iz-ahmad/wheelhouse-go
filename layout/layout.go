// Package layout arranges the fields of a form, and the columns of a resource's
// Detail, the page a record is read on:
//
//	layout.Tabs(
//		layout.Tab("General", layout.Grid(2, field.Text("name"), field.Email("email"))),
//		layout.Tab("Contact", field.Text("phone")),
//	)
package layout

import "github.com/iz-ahmad/wheelhouse-go/internal/spec"

// Node is a field, or a box of further nodes.
type Node interface{ Node() spec.Node }

// TabNode is one tab of Tabs.
type TabNode struct{ spec spec.Node }

type box struct{ spec spec.Node }

func (b box) Node() spec.Node { return b.spec.Clone() }

// Stack puts nodes one below another.
func Stack(nodes ...Node) Node { return of("stack", nodes) }

// Grid puts nodes side by side in 1 to 4 columns, and in one on a narrow screen.
func Grid(columns int, nodes ...Node) Node {
	out := of("grid", nodes)
	out.spec.Columns = columns

	return out
}

// Section is a titled card.
func Section(title string, nodes ...Node) Node {
	out := of("section", nodes)
	out.spec.Title = title

	return out
}

// Tabs shows one tab at a time.
func Tabs(tabs ...TabNode) Node {
	out := box{spec.Node{Kind: "tabs"}}
	for _, tab := range tabs {
		out.spec.Children = append(out.spec.Children, tab.spec.Clone())
	}

	return out
}

// Tab is a titled page of Tabs.
func Tab(title string, nodes ...Node) TabNode {
	out := of("tab", nodes).spec
	out.Title = title

	return TabNode{out}
}

// Side is the card beside the form, for its state. It goes directly in the
// form's outermost Stack.
func Side(nodes ...Node) Node { return of("side", nodes) }

func of(kind string, nodes []Node) box {
	out := box{spec.Node{Kind: kind}}
	for _, node := range nodes {
		if node != nil {
			out.spec.Children = append(out.spec.Children, node.Node())
		}
	}

	return out
}
