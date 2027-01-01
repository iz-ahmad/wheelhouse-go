package testapp

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/web"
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

// Widget has database defaults and a unique name.
type Widget struct {
	model.Model
	ID     int64
	Name   string
	Active bool  `db:",default"`
	Rank   int64 `db:",default"`
}

// Gadget's hooks write what happened to it in Trail.
type Gadget struct {
	model.Model
	ID    int64
	Name  string
	Trail string
}

func (g *Gadget) Creating(context.Context) error {
	g.Trail = "creating"

	return nil
}

func (g *Gadget) Updating(_ context.Context, values db.Values) error {
	if g.Name == "locked" {
		return web.Errorf(423, "This one is locked.")
	}
	values["trail"] = g.Trail + " updating"

	return nil
}

func (g *Gadget) Deleting(context.Context) error {
	if g.Name == "keep" {
		return errors.New("this one stays")
	}

	return nil
}

// Code has a key that is text the application chooses.
// Device is keyed by a UUID.
type Device struct {
	model.Model
	ID   uuid.UUID
	Name string
}

type Code struct {
	model.Model
	ID   string
	Name string
}

// Ticket is keyed by text the application chooses, so the order of its keys
// doesn't say which is newer.
type Ticket struct {
	model.Model
	ID                   string
	CreatedAt, UpdatedAt time.Time
}

// Part is held to its category and to its check by the database.
type Part struct {
	model.Model
	ID         int64
	CategoryID int64
	Name       string
	Qty        int64
	Category   *Category `model:"belongs_to"`
}

// Fee is money in a small integer, so that an amount can be too large for it.
type Fee struct {
	Amount   int16
	Currency string
}

// Meeting has the kinds of column that Product lacks.
type Meeting struct {
	model.Model
	ID       int64
	Name     string
	Note     *string
	StartsAt *time.Time
	Ratio    *float64
	Seats    uint8
	Fee      Fee `db:",embed"`
	Online   *bool
	Deposit  *int64
	Alias    sql.NullString
}

// Gauge holds a number in single precision.
type Gauge struct {
	model.Model
	ID      int64
	Name    string
	Reading float32
}

// Price is an amount that may be empty, in a currency column that may not.
type Price struct {
	Amount   *int64
	Currency string
}

type Offer struct {
	model.Model
	ID    int64
	Name  string
	Price Price `db:",embed"`
}

// Order has no column to call it by but its key.
type Order struct {
	model.Model
	ID    int64
	Total int64
}

type Shipment struct {
	model.Model
	ID      int64
	OrderID int64
	Order   *Order `model:"belongs_to"`
}

// Sample has a date, a decimal and a time that can't be empty.
type Sample struct {
	model.Model
	ID      int64
	Day     date.Date
	Amount  numeric.Decimal
	TakenAt time.Time
	Memo    string
	Level   Level
}

// Level is kept as a number and written as a word.
type Level int

func (l Level) MarshalText() ([]byte, error) { return []byte("level " + strconv.Itoa(int(l))), nil }

func (l *Level) UnmarshalText(text []byte) error {
	n, err := strconv.Atoi(strings.TrimPrefix(string(text), "level "))
	*l = Level(n)

	return err
}

// Folder and Note have a trash.
type Folder struct {
	model.Model
	ID        int64
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

type Note struct {
	model.Model
	ID        int64
	Title     string
	FolderID  *int64
	Body      *string
	Rank      int64
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
	Folder    *Folder `model:"belongs_to"`
}
