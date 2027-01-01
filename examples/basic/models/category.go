package models

import (
	"time"

	"go.laravel.com/model"
)

type Category struct {
	model.Model
	ID          int64
	Name        string
	Slug        string
	Description *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// The advanced filter counts them.
	Products []Product `model:"has_many"`
}
