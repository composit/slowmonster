package tickets_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/composit/slowmo/cli/testhelper"
)

func TestStartTime(t *testing.T) {
	c := &testTimeClient{}
	u := testhelper.NewReturner()

	tm := time.Now().UTC()
	if err := tickets.Start(c, u, 123, &tm); err != nil {
		t.Error(err)
	}
}

func TestStartBadTime(t *testing.T) {
	c := &testTimeClient{}
	u := testhelper.NewReturner()

	tm := time.Now().UTC()
	// a ticket id that the user does not have access to
	err := tickets.Start(c, u, 456, &tm)
	if err == nil {
		t.Error("should have failed to start the ticket")
	}

	if !strings.Contains(err.Error(), "there was an error starting the ticket") {
		t.Errorf("bad error message: %c", err)
	}
}

func TestStopTime(t *testing.T) {
	c := &testTimeClient{}
	u := testhelper.NewReturner()

	tm := time.Now().UTC()
	if err := tickets.Stop(c, u, 789, &tm); err != nil {
		t.Error(err)
	}
}

func TestBreakTime(t *testing.T) {
	c := &testTimeClient{}
	u := testhelper.NewReturner()

	tm := time.Now().UTC()
	if err := tickets.Break(c, u, 234, &tm); err != nil {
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

	if strings.Contains(string(tj), "ticket_id") {
		t.Errorf("should not include ticket_id: %s", tj)
	}

	if strings.Contains(string(tj), "description") {
		t.Errorf("should not include description: %s", tj)
	}

	if strings.Contains(string(tj), "started_at") {
		t.Errorf("should not include started_at: %s", tj)
	}

	if strings.Contains(string(tj), "broke_at") {
		t.Errorf("should not contain broke_at: %s", tj)
	}

	if strings.Contains(string(tj), "ended_at") {
		t.Errorf("should not contain ended_at: %s", tj)
	}
}

func TestListTimes(t *testing.T) {
	c := &testTimeClient{}
	u := testhelper.NewReturner()

	if err := tickets.ListTimes(c, u); err != nil {
		t.Error(err)
	}
}
