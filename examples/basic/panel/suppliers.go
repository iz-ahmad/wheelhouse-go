package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/relation"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
	"app/policies"
)

// Suppliers writes its policy and its table. Its form is derived.
type Suppliers struct{ resource.Base[models.Supplier] }

func (Suppliers) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Text("contact_email").Sortable(),
		column.Text("country").Sortable(),
		column.Boolean("active").Sortable().Editable(),
		column.DateTime("created_at").Since().Sortable(),
	}
}

// Relations keeps what is asked for each product on its link.
func (Suppliers) Relations() []relation.Relation {
	return []relation.Relation{
		relation.Of("products").Pivot(
			field.Decimal("price").Label("Supply price").Required().Min(0),
			field.Text("note").Max(200),
		),
	}
}

func (Suppliers) Policy() policy.Policy {
	return policy.For[models.User, models.Supplier]{
		ViewAny:    policies.Admins,
		View:       policies.Any[models.Supplier](policies.Admins),
		Create:     policies.Admins,
		Update:     policies.Any[models.Supplier](policies.Admins),
		Delete:     policies.Any[models.Supplier](policies.Admins),
		AllRecords: true,
	}
}
