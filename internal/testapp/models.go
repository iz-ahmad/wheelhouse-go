package testapp

import (
	"strconv"

	"go.laravel.com/model"
)

// User is the application's user.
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

// Money is a price, stored in two columns.
type Money struct {
	Amount   int64
	Currency string
}

// Post is a post written by a user in a team.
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

// Tag labels posts.
type Tag struct {
	model.Model
	ID   int64
	Name string
}

// Profile is what a user says about themselves.
type Profile struct {
	model.Model
	ID     int64
	UserID int64
	Bio    string
}

// Comment is a comment on a post.
type Comment struct {
	model.Model
	ID     int64
	PostID int64
	Body   string
}
