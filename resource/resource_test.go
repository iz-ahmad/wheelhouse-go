package resource_test

import (
	"reflect"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestBaseNamesTheModelButDoesNotDescribeTheResource(t *testing.T) {
	t.Parallel()

	base := resource.Base[testapp.Post]{}

	if got := base.ModelType(); got != reflect.TypeFor[testapp.Post]() {
		t.Errorf("got %s", got)
	}
	// A resource that forgets Meta must not compile as a Resource.
	if _, ok := any(base).(resource.Resource); ok {
		t.Error("Base alone is a Resource")
	}
}
