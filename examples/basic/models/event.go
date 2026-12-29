package models

import (
	"time"

	"go.laravel.com/model"
)

// EventKind is what an event was about.
type EventKind string

// The kinds of event.
const (
	OrderPlaced EventKind = "order"
	PaymentMade EventKind = "payment"
	SignedIn    EventKind = "sign_in"
	Failed      EventKind = "error"
)

// Event is something the shop's systems did. There are too many to number the
// pages of.
type Event struct {
	model.Model
	ID         int64
	Kind       EventKind
	Summary    string
	DurationMs int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
