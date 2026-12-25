package records_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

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

func TestEmptyValuesSortAsTheSmallest(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	old, recent := date.Of(time.Date(2001, 5, 1, 0, 0, 0, 0, time.UTC)), date.Of(time.Date(2020, 5, 1, 0, 0, 0, 0, time.UTC))
	for _, product := range []testapp.Product{
		{Name: "recent", ReleasedOn: &recent}, {Name: "none"}, {Name: "old", ReleasedOn: &old},
	} {
		if err := model.Create(ctx, &product); err != nil {
			t.Fatal(err)
		}
	}

	for desc, want := range map[bool][]string{false: {"none", "old", "recent"}, true: {"recent", "old", "none"}} {
		page, err := records.Of[testapp.Product]().List(ctx, records.Query{
			Scope: records.Everything, Columns: []string{"name"}, Sort: "released_on", Key: "id", Desc: desc,
			Page: pagination.Page{Number: 1, Size: 10},
		})
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, record := range page.Records {
			got = append(got, record.(*testapp.Product).Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("desc %v: got %v, want %v", desc, got, want)
		}
	}
}
