// Package models holds the application's models.
package models

import (
	"strconv"

	"go.laravel.com/model"
)

// User is someone who can sign in.
type User struct {
	model.Model
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	IsAdmin       bool
}

// AuthIdentifier returns the user's ID.
func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

// AuthPassword returns the user's password hash.
func (u User) AuthPassword() string { return u.Password }

// AuthRememberToken returns the token that keeps the user signed in.
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}
