package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
	"app/policies"
)

// Tags writes only its policy: staff pick tags, and only an admin makes them.
type Tags struct{ resource.Base[models.Tag] }

func (Tags) Policy() policy.Policy {
	return policy.For[models.User, models.Tag]{
		ViewAny:    policies.Staff,
		View:       policies.Any[models.Tag](policies.Staff),
		Create:     policies.Admins,
		Update:     policies.Any[models.Tag](policies.Admins),
		Delete:     policies.Any[models.Tag](policies.Admins),
		AllRecords: true,
	}
}
