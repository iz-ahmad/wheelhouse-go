package feature_test

import (
	"testing"

	"app/tests"
)

// The events are the one table large enough for the doctor to look at.
func TestTheDoctorAsksForNoIndex(t *testing.T) {
	t.Parallel()

	client := tests.New(t, nil)
	client.Seed("events")

	client.Command("wheelhouse:doctor").AssertErrorOutputMissing("no index").AssertOutputMissing("no index")
}
