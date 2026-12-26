// Package panel describes the store's resources.
package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

// Products is written out. Categories needs no code at all.
type Products struct{ resource.Base[models.Product] }

func (Products) Meta() resource.Meta {
	return resource.Meta{Group: "Shop", Icon: "package", Count: true}
}

func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Text("category.name").Label("Category"),
		column.Badge("status").Tones(map[any]column.Tone{
			models.Draft:    column.Neutral,
			models.Live:     column.Positive,
			models.Archived: column.Warning,
		}),
		column.Money("price").Sortable(),
		column.Number("stock").Sortable(),
		column.DateTime("created_at").Label("Created").Since().Sortable(),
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
