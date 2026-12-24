// Package models holds the application's models.
package models

import (
	"strconv"

	"go.laravel.com/model"
)

type User struct {
	model.Model
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	IsAdmin       bool
}

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

func (u User) AuthPassword() string { return u.Password }

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}
