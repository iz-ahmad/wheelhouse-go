package wheelhouse_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
)

type user struct{}

func (user) AuthIdentifier() string    { return "1" }
func (user) AuthPassword() string      { return "" }
func (user) AuthRememberToken() string { return "" }

func TestAnApplicationBootsWithThePanel(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{wheelhouse.New[user]()}})

	client.Get("/").AssertNotFound()
}
