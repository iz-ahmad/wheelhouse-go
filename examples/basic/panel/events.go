package panel

import (
	"context"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"

	"app/models"
	"app/policies"
)

// Events is a large list: it is paged by cursor, and counted up to 10,000.
type Events struct{ resource.Base[models.Event] }

func (Events) Meta() resource.Meta {
	return resource.Meta{Group: "Activity", Icon: "activity", Count: true, Paging: resource.CursorPaging, Total: resource.CappedTotal}
}

// Policy lets staff read what happened. Nobody writes an event by hand.
func (Events) Policy() policy.Policy {
	return policy.For[models.User, models.Event]{
		ViewAny:    policies.Staff,
		View:       policies.Any[models.Event](policies.Staff),
		Export:     policies.Staff,
		Delete:     policies.Any[models.Event](policies.Admins),
		AllRecords: true,
	}
}

func (Events) Table() []column.Column {
	return []column.Column{
		column.Text("summary"),
		column.Badge("kind").Tones(map[any]column.Tone{models.Failed: column.Warning}),
		column.Number("duration_ms").Label("Duration (ms)").Sortable().Max(),
		column.DateTime("created_at").Label("Happened").Since().Sortable(),
	}
}

func (Events) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("kind").Options(models.OrderPlaced, models.PaymentMade, models.SignedIn, models.Failed),
		filter.DateRange("created_at").Label("Happened"),
	}
}

func (Events) Tabs() []tab.Tab {
	return []tab.Tab{
		tab.All(),
		tab.Where("errors", func(_ context.Context, q *model.Builder[models.Event]) *model.Builder[models.Event] {
			return q.WhereEq("kind", models.Failed)
		}),
	}
}
