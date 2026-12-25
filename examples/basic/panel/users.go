package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
	"app/policies"
)

// Users has a policy so that only admins may change a role.
type Users struct{ resource.Base[models.User] }

func (Users) Policy() policy.Policy {
	return policy.For[models.User, models.User]{
		ViewAny:    policies.Staff,
		View:       policies.Any[models.User](policies.Staff),
		Update:     policies.Any[models.User](policies.Admins),
		Delete:     policies.Any[models.User](policies.Admins),
		AllRecords: true,
	}
}
