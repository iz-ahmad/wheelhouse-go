package models

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/numeric"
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
	Products     []SupplierProduct `model:"belongs_to_many"`
}

// Supply is what a supplier asks for a product.
type Supply struct {
	Price     *numeric.Decimal
	Note      *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SupplierProduct is one of a supplier's products, with what is asked for it.
type SupplierProduct struct {
	Product
	Join Supply `model:"join"`
}
