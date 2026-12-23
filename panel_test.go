package wheelhouse_test

import (
	"testing"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestAnApplicationBootsWithThePanel(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[testapp.User]())

	client.Get("/").AssertNotFound()
}
