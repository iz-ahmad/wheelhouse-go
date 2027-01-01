package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
	"app/policies"
)

// Customers has its own policy: support sees one region.
type Customers struct{ resource.Base[models.Customer] }

func (Customers) Meta() resource.Meta {
	return resource.Meta{Group: "People", Icon: "contact", DefaultSort: "name"}
}

func (Customers) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Text("email").Searchable(),
		column.Badge("region").Labels(map[any]string{"eu": "Europe", "us": "United States", "apac": "Asia Pacific"}),
		column.Number("orders").Sortable(),
		column.Text("notes.title").Label("Notes").HiddenByDefault(),
		column.Date("joined_on").Label("Joined").Sortable(),
		column.DateTime("created_at").Label("Added").Sortable().HiddenByDefault(),
	}
}

func (Customers) Policy() policy.Policy {
	return policy.For[models.User, models.Customer]{
		ViewAny: policies.Staff,
		View:    policies.Any[models.Customer](policies.Staff),
		Create:  policies.Staff,
		Update:  policies.Any[models.Customer](policies.Staff),
		Delete:  policies.Any[models.Customer](policies.Admins),
		Scope:   policies.VisibleCustomers,
	}
}
