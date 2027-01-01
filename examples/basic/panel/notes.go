package panel

import (
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/resource"

	"app/models"
)

// Notes are about a product or a customer. The form is derived.
type Notes struct{ resource.Base[models.Note] }

func (Notes) Meta() resource.Meta {
	return resource.Meta{Group: "Activity", Icon: "message-square"}
}

func (Notes) Table() []column.Column {
	return []column.Column{
		column.Text("title").Searchable(),
		column.Text("subject"),
		column.DateTime("created_at").Label("Added").Since().Sortable(),
	}
}
