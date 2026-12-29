package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

type counted struct {
	Count int  `json:"count"`
	More  bool `json:"more"`
}

type events struct {
	Data []struct {
		Key string `json:"key"`
	} `json:"data"`
	Total       *int    `json:"total"`
	TotalCapped bool    `json:"total_capped"`
	NextCursor  *string `json:"next_cursor"`
}

// There are too many events to number their pages, or to count them all.
func TestEventsAreTooManyToNumberOrCount(t *testing.T) {
	t.Parallel()

	client := tests.SignIn(t, "support@example.com")
	client.Seed("events")

	first := answer[events](t, client, "/resources/events/records")
	if first.Total == nil || *first.Total != 10_000 || !first.TotalCapped || first.NextCursor == nil {
		t.Fatalf("got %v, capped %v, next %v", first.Total, first.TotalCapped, first.NextCursor)
	}
	second := answer[events](t, client, "/resources/events/records?cursor="+url.QueryEscape(*first.NextCursor))
	if len(second.Data) != 25 || second.Data[0].Key == first.Data[0].Key {
		t.Errorf("the second page holds %d", len(second.Data))
	}

	// A filter leaves few enough to count.
	if got := answer[counted](t, client, "/resources/events/matching?filter=kind:error"); got != (counted{Count: 4285}) {
		t.Errorf("errors: got %+v", got)
	}
	if got := answer[counted](t, client, "/resources/events/matching"); got != (counted{Count: 10_000, More: true}) {
		t.Errorf("all: got %+v", got)
	}
}
