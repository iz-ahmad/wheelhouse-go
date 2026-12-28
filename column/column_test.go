package column_test

import (
	"context"
	"slices"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestEveryColumnHasItsKindAndName(t *testing.T) {
	t.Parallel()

	for kind, c := range map[spec.Kind]column.Column{
		"text": column.Text("a"), "number": column.Number("a"), "decimal": column.Decimal("a"),
		"money": column.Money("a"), "badge": column.Badge("a"), "boolean": column.Boolean("a"),
		"date": column.Date("a"), "datetime": column.DateTime("a"),
	} {
		if got := c.Spec(); got.Kind != kind || got.Name != "a" {
			t.Errorf("%s: got %q %q", kind, got.Kind, got.Name)
		}
	}
}

func TestChainingNeverChangesTheOriginal(t *testing.T) {
	t.Parallel()

	base := column.Badge("status")
	tones := map[any]column.Tone{testapp.Live: column.Positive}
	labels := map[any]string{testapp.Live: "On sale"}
	toned := base.Tones(tones).Labels(labels).Sortable().Searchable().Label("State").Help("Where it is")
	tones[testapp.Draft] = column.Negative
	labels[testapp.Draft] = "Hidden"

	if got := base.Spec(); got.Tones != nil || got.Sortable || got.Label != "" {
		t.Errorf("the original changed: %+v", got)
	}
	got := toned.Spec()
	if !got.Sortable || !got.Searchable || got.Label != "State" || got.Help != "Where it is" {
		t.Errorf("got %+v", got)
	}
	if len(got.Tones) != 1 || got.Tones[testapp.Live] != "positive" {
		t.Errorf("got tones %v: the column must keep its own copy", got.Tones)
	}
	if len(got.Labels) != 1 || got.Labels[testapp.Live] != "On sale" {
		t.Errorf("got labels %v: the column must keep its own copy", got.Labels)
	}

	got.Tones[testapp.OutOfStock] = "warning"
	if len(toned.Spec().Tones) != 1 {
		t.Error("changing a spec changed the column")
	}
}

func TestEditableReturnsACopy(t *testing.T) {
	t.Parallel()

	base := column.Number("stock")
	editable := base.Editable()

	if base.Spec().Editable || !editable.Spec().Editable {
		t.Errorf("got %+v and %+v", base.Spec(), editable.Spec())
	}
}

func TestTheOtherOptions(t *testing.T) {
	t.Parallel()

	got := column.DateTime("created_at").Since().Currency("EUR").Cents().
		Display(func(context.Context, any) string { return "shown" }).Spec()

	if !got.Since || !got.Cents || got.Currency != "EUR" || got.Display == nil || got.Display(context.Background(), nil) != "shown" {
		t.Errorf("got %+v", got)
	}
}

func TestEachTotalIsAskedForOnce(t *testing.T) {
	t.Parallel()

	stock := column.Number("stock").Sum()
	all := stock.Avg().Sum().Min().Max().Count()

	if got := all.Spec().Totals; !slices.Equal(got, []string{"sum", "avg", "min", "max", "count"}) {
		t.Errorf("got %q", got)
	}
	if got := stock.Spec().Totals; !slices.Equal(got, []string{"sum"}) {
		t.Errorf("the first was changed: %q", got)
	}
}
