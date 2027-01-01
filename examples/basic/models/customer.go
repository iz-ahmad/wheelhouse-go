package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type Customer struct {
	model.Model
	ID        int64
	Name      string
	Email     string
	Region    string
	Orders    int
	JoinedOn  date.Date
	CreatedAt time.Time
	UpdatedAt time.Time
	Notes     []Note `model:"morph_many,name=subject"`
}

// NotableName lets a note be about a customer.
func (c Customer) NotableName() string { return c.Name }
