package wheelhouse_test

import (
	"context"

	"go.laravel.com/auth"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	models "github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// The code of the skill file, so that it compiles.

// Posts is the panel's resource for models.Post.
type Posts struct{ resource.Base[models.Post] }

// Policy lets admins list and read posts, and nobody change them.
func (Posts) Policy() policy.Policy {
	return policy.For[models.User, models.Post]{
		ViewAny:    admins,
		View:       func(*models.Post) auth.Ability[models.User] { return admins() },
		AllRecords: true,
	}
}

func admins() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error { return auth.Allow(user.IsAdmin) }
}

func Example_skill() {
	wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
		cfg.Resources = []resource.Resource{
			resource.Of[models.Tag](),
			Posts{},
		}
	})
}
