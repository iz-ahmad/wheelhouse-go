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
}
