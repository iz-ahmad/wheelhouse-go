package models

import (
	"time"

	"go.laravel.com/model"
)

type Tag struct {
	model.Model
	ID        int64
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
