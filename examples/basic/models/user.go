// Package models holds the application's models.
package models

import (
	"strconv"
	"time"

	"go.laravel.com/model"
)

// The roles a user can have.
const (
	Admin   = "admin"
	Support = "support"
	Member  = "member"
)

type User struct {
	model.Model
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	Role          string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Staff reports whether the user works for the store.
func (u User) Staff() bool { return u.Role == Admin || u.Role == Support }

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

func (u User) AuthPassword() string { return u.Password }

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}
