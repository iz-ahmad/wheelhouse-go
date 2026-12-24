package testapp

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
	Posts         []Post   `model:"has_many,foreign_key=author_id"`
	Profile       *Profile `model:"has_one"`
}

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

func (u User) AuthPassword() string { return u.Password }

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

type Money struct {
	Amount   int64
	Currency string
}

type Post struct {
	model.Model
	ID       int64
	TeamID   int64
	AuthorID int64
	Title    string
	Body     *string
	Price    Money     `db:",embed"`
	Internal string    `db:"-"`
	Author   *User     `model:"belongs_to"`
	Tags     []Tag     `model:"belongs_to_many"`
	Comments []Comment `model:"has_many"`
}

type Tag struct {
	model.Model
	ID   int64
	Name string
}

type Profile struct {
	model.Model
	ID     int64
	UserID int64
	Bio    string
}

type Comment struct {
	model.Model
	ID     int64
	PostID int64
	Body   string
}
