package resource_test

import (
	"reflect"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestBaseAloneIsAResource(t *testing.T) {
	t.Parallel()

	var base resource.Resource = resource.Base[testapp.Post]{}

	if got := base.ModelType(); got != reflect.TypeFor[testapp.Post]() {
		t.Errorf("got %s", got)
	}
	if got := base.Records().ModelType(); got != reflect.TypeFor[testapp.Post]() {
		t.Errorf("got records of %s", got)
	}
}
