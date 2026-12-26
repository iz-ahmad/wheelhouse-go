package models

import "time"

// User signs in.
type User struct {
	ID        int64
	Password  string    `json:"-"`
	CreatedAt time.Time // set on insert
	IsAdmin   bool      `json:"-"`
}
