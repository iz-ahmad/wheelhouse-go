package seeders

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

// Far more than the panel counts.
const eventCount = 30_000

func events(ctx context.Context) error {
	newest := date.Now(ctx).UTC().Truncate(time.Second)
	rows := make([]db.Values, 0, 1000)
	for id := 1; id <= eventCount; id++ {
		kind, summary := models.OrderPlaced, fmt.Sprintf("Order %d was placed", 1000+id)
		switch {
		case id%7 == 0:
			kind, summary = models.Failed, fmt.Sprintf("Payment %d timed out", 1000+id)
		case id%3 == 1:
			kind, summary = models.PaymentMade, fmt.Sprintf("Payment %d was received", 1000+id)
		case id%3 == 2:
			kind, summary = models.SignedIn, fmt.Sprintf("Sign-in %d from the web", 1000+id)
		}
		at := newest.Add(-time.Duration(eventCount-id) * 3 * time.Minute)
		rows = append(rows, db.Values{
			"id": id, "kind": kind, "summary": summary, "duration_ms": 4 + (id*37)%900, "created_at": at, "updated_at": at,
		})
		if len(rows) == cap(rows) || id == eventCount {
			if err := insert(ctx, "events", rows); err != nil {
				return err
			}
			rows = rows[:0]
		}
	}

	return nil
}
