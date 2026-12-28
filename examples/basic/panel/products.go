// Package panel describes the store's resources.
package panel

import (
	"context"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"

	"app/models"
)

// Products is written out. Categories needs no code at all.
type Products struct{ resource.Base[models.Product] }

func (Products) Meta() resource.Meta {
	return resource.Meta{Group: "Shop", Icon: "package", Count: true}
}

func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable().Editable(),
		column.Text("category.name").Label("Category"),
		column.Badge("status").Tones(map[any]column.Tone{
			models.Draft:    column.Neutral,
			models.Live:     column.Positive,
			models.Archived: column.Warning,
		}).Editable(),
		column.Money("price").Sortable().Sum().Avg(),
		column.Number("stock").Sortable().Editable().Sum(),
		column.DateTime("created_at").Label("Created").Since().Sortable(),
	}
}

func (Products) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status").Options(models.Draft, models.Live, models.Archived),
		filter.BelongsTo("category"),
		filter.NumberRange("stock"),
		filter.NumberRange("price").Currency("EUR"),
		filter.DateRange("created_at"),
		filter.DateRange("available_on").Label("Available from"),
	}
}

func (Products) Tabs() []tab.Tab {
	return []tab.Tab{
		tab.All(),
		tab.Where("live", inStatus(models.Live)),
		tab.Where("drafts", inStatus(models.Draft)),
		tab.Where("low-stock", func(_ context.Context, q *model.Builder[models.Product]) *model.Builder[models.Product] {
			return q.Where("stock", "<", 10)
		}),
	}
}

func inStatus(status models.ProductStatus) func(context.Context, *model.Builder[models.Product]) *model.Builder[models.Product] {
	return func(_ context.Context, q *model.Builder[models.Product]) *model.Builder[models.Product] {
		return q.WhereEq("status", status)
	}
}

func (Products) Form() layout.Node {
	return layout.Stack(
		layout.Tabs(
			layout.Tab("Details", layout.Grid(2,
				field.Text("name").Required().Max(200),
				field.BelongsTo("category"),
				field.Money("price").Currency("EUR", "USD"),
				field.Decimal("weight").Label("Weight (kg)").Min(0),
			)),
			layout.Tab("Stock", layout.Grid(2,
				field.Number("stock").Min(0),
				field.DateTime("restocked_at").Label("Last restocked"),
			)),
		),
		layout.Side(
			field.Select("status").Options(models.Draft, models.Live, models.Archived),
			field.Date("available_on").Label("Available from").
				VisibleWhen(cond.Eq("status", models.Draft)),
		),
	)
}
