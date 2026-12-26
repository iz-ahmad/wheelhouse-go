package testapp

import (
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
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

type Status string

const (
	Draft      Status = "draft"
	Live       Status = "live"
	OutOfStock Status = "out_of_stock"
)

// Options are the statuses a form offers.
func (Status) Options() []Status { return []Status{Draft, Live, OutOfStock} }

type Category struct {
	model.Model
	ID     int64
	TeamID int64
	Name   string
}

type Product struct {
	model.Model
	ID          int64
	Name        string
	Description *string
	Status      Status
	Price       Money `db:",embed"`
	CategoryID  *int64
	Weight      *numeric.Decimal
	Stock       int64
	Active      bool
	APIToken    *string
	CostNote    string `json:"-"`
	ReleasedOn  *date.Date
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Category    *Category `model:"belongs_to"`
}
