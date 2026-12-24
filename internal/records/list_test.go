package records_test

import (
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestNoScopeMeansNoListAndNoRecordsByKey(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	source := records.Of[testapp.Category]()

	if _, err := source.List(ctx, records.Query{Columns: []string{"name"}, Sort: "id", Key: "id"}); err == nil {
		t.Error("a list without a scope was read")
	}
	for name, keys := range map[string][]any{"some keys": {int64(1)}, "no keys": nil} {
		if _, err := source.ByKeys(ctx, nil, "id", []string{"name"}, keys); err == nil {
			t.Errorf("%s: records without a scope were read", name)
		}
	}
}
