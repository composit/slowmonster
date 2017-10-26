package tickets_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/tickets"
)

func TestStartTime(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.Start(s, 123, time.Now()); err != nil {
		t.Error(err)
	}
}

func TestStartBadTime(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	// a ticket id that the user does not have access to
	err := tickets.Start(s, 456, time.Now())
	if err == nil {
		t.Error("should have failed to start the ticket")
	}

	if !strings.Contains(err.Error(), "there was an error starting the ticket") {
		t.Errorf("bad error message: %s", err)
	}
}

func TestStopTime(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.Stop(s, 789, time.Now()); err != nil {
		t.Error(err)
	}
}

func TestBreakTime(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.Break(s, 234, time.Now()); err != nil {
		t.Error(err)
	}
}

// make sure the json doesn't include time "zero values"
func TestTimeValuesAreNullInJSON(t *testing.T) {
	tm := tickets.Time{}
	tj, err := json.Marshal(tm)
	if err != nil {
		t.Error(err)
	}

	if !strings.Contains(string(tj), `"started_at":null`) {
		t.Errorf("started at is not null: %s", tj)
	}

	if !strings.Contains(string(tj), `"broke_at":null`) {
		t.Errorf("broke at is not null: %s", tj)
	}

	if !strings.Contains(string(tj), `"ended_at":null`) {
		t.Errorf("ended at is not null: %s", tj)
	}
}
