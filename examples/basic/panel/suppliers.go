package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
	"app/policies"
)

// Suppliers writes only its policy, so its columns are derived.
type Suppliers struct{ resource.Base[models.Supplier] }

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
