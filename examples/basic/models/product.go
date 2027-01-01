package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

// ProductStatus is where a product is in its life.
type ProductStatus string

// The states of a product.
const (
	Draft    ProductStatus = "draft"
	Live     ProductStatus = "live"
	Archived ProductStatus = "archived"
)

// Money is an amount in a currency's minor units, such as cents.
type Money struct {
	Amount   *int64
	Currency *string
}

type Product struct {
	model.Model
	ID          int64
	Name        string
	Description *string
	CategoryID  *int64
	Status      *ProductStatus
	Price       Money `db:",embed"`
	Stock       *int
	// Weight is in kilograms.
	Weight      *numeric.Decimal
	RestockedAt *time.Time
	AvailableOn *date.Date
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
	Category    *Category `model:"belongs_to"`
	Tags        []Tag     `model:"belongs_to_many"`
	Notes       []Note    `model:"morph_many,name=subject"`
}

// NotableName lets a note be about a product.
func (p Product) NotableName() string { return p.Name }
