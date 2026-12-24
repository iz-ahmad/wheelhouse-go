package models

import (
	"time"

	"go.laravel.com/model"
)

type Supplier struct {
	model.Model
	ID           int64
	Name         string
	ContactEmail string
	Country      string
	Active       bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
