package models

import (
	"time"

	"go.laravel.com/model"
)

// Notable is what a note can be about: a product or a customer.
type Notable interface{ NotableName() string }

type Note struct {
	model.Model
	ID          int64
	Title       string
	SubjectType string
	SubjectID   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Subject     Notable `model:"morph_to"`
}
