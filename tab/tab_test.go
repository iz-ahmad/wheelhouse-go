package tab_test

import (
	"context"
	"reflect"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

type key struct{}

func live(ctx context.Context, q *model.Builder[testapp.Product]) *model.Builder[testapp.Product] {
	if ctx.Value(key{}) != "asked" {
		return nil
	}

	return q.Where("active", "=", true)
}

func TestATabHasItsNameAndModel(t *testing.T) {
	t.Parallel()

	got := tab.Where("live", live)
	if got.Name() != "live" || got.Text() != "" || !got.Counted() || got.ModelType() != reflect.TypeFor[testapp.Product]() {
		t.Errorf("%+v", got)
	}
	all := tab.All()
	if all.Name() != "all" || all.ModelType() != nil || !all.Counted() {
		t.Errorf("%+v", all)
	}
}

func TestATabNarrowsItsOwnModelOnly(t *testing.T) {
	t.Parallel()

	narrow := tab.Where("live", live).Narrow(context.WithValue(context.Background(), key{}, "asked"))

	q := model.Query[testapp.Product]()
	if got, ok := narrow(q).(*model.Builder[testapp.Product]); !ok || got == nil {
		t.Errorf("its own model's query is lost: %v", got)
	}
	if got := narrow(model.Query[testapp.Category]()); got != nil {
		t.Errorf("another model's query is narrowed to %v", got)
	}
}

func TestAllNarrowsNothing(t *testing.T) {
	t.Parallel()

	if tab.All().Narrow(context.Background()) != nil {
		t.Error("All narrows the list")
	}
}

func TestChainingNeverChangesTheOriginal(t *testing.T) {
	t.Parallel()

	plain := tab.Where("live", live)
	changed := plain.Label("On sale").NoCount()

	if plain.Text() != "" || !plain.Counted() {
		t.Errorf("the original changed: %+v", plain)
	}
	if changed.Text() != "On sale" || changed.Counted() || changed.Name() != "live" {
		t.Errorf("%+v", changed)
	}
}
