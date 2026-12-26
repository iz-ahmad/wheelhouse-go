package models

import "strconv"

type User struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"-"`
	IsAdmin  bool   `json:"-" db:",default"`
}

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
