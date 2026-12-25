// Package panel describes the store's resources.
package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/column"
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
