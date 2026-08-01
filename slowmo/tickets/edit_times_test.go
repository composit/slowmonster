package tickets_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

const (
	startTimeNano = 1483228861000000000 // 2017-01-01 00:01:01 UTC
	timeStr       = "123 | 456 | good ticket | 2017-01-01 00:01:01 | 2017-01-01 00:01:03\n"
)

func TestEditTimesNoChange(t *testing.T) {
	t.Parallel()

	s := &testTimeClient{
		Times: []*api.Time{{
			Id:          "123",
			TicketId:    "456",
			Description: "good ticket",
			StartedAt:   startTimeNano,
			EndedAt:     startTimeNano + 2000000000,
		}},
		Error: nil,
	}
	r := testhelper.NewReturner()
	r.SetEdits([]byte(timeStr), []byte(timeStr))

	if err := tickets.EditTimes(t.Context(), s, r, []string{}, time.Time{}, time.Time{}); err != nil {
		t.Error(err)
	}
}

func TestEditTimesCreate(t *testing.T) {
	t.Parallel()

	newTime := " | 012 | second ticket | 2017-01-02 00:01:01 | 2017-01-02 00:01:03\n"

	s := &testTimeClient{
		Times: []*api.Time{{
			Id:          "123",
			TicketId:    "456",
			Description: "good ticket",
			StartedAt:   startTimeNano,
			EndedAt:     startTimeNano + 2000000000,
		}},
		Error: nil,
	}
	r := testhelper.NewReturner()
	r.SetEdits([]byte(timeStr), []byte(timeStr+newTime))

	ogCreateCount := s.createCount

	if err := tickets.EditTimes(t.Context(), s, r, []string{}, time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if s.createCount != ogCreateCount+1 {
		t.Error("the create endpoint was not called")
	}
}

func TestEditTimesUpdate(t *testing.T) {
	t.Parallel()

	updatedTime := "123 | 456 | good ticket | 2017-01-02 00:01:01 | 2017-01-02 00:01:03\n"

	s := &testTimeClient{
		Times: []*api.Time{{
			Id:          "123",
			TicketId:    "456",
			Description: "good ticket",
			StartedAt:   startTimeNano,
			EndedAt:     startTimeNano + 2000000000,
		}},
		Error: nil,
	}
	r := testhelper.NewReturner()
	r.SetEdits([]byte(timeStr), []byte(updatedTime))

	ogUpdateCount := s.updateCount

	if err := tickets.EditTimes(t.Context(), s, r, []string{}, time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if s.updateCount != ogUpdateCount+1 {
		t.Error("the update endpoint was not called")
	}
}

func TestEditTimesDelete(t *testing.T) {
	t.Parallel()

	s := &testTimeClient{
		Times: []*api.Time{{
			Id:          "123",
			TicketId:    "456",
			Description: "good ticket",
			StartedAt:   startTimeNano,
			EndedAt:     startTimeNano + 2000000000,
		}},
		Error: nil,
	}
	r := testhelper.NewReturner()
	r.SetEdits([]byte(timeStr), []byte(""))

	ogDeleteCount := s.deleteCount

	if err := tickets.EditTimes(t.Context(), s, r, []string{}, time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if s.deleteCount != ogDeleteCount+1 {
		t.Error("the delete endpoint was not called")
	}
}

func TestLineErrors(t *testing.T) {
	t.Parallel()

	updatedTime := "123 | 456 | good ticket | not-a-date | 2017-01-02 00:01:03\n"

	s := &testTimeClient{
		Times: []*api.Time{{
			Id:          "123",
			TicketId:    "456",
			Description: "good ticket",
			StartedAt:   startTimeNano,
			EndedAt:     startTimeNano + 2000000000,
		}},
		Error: nil,
	}
	r := testhelper.NewReturner()
	r.SetEdits([]byte(timeStr), []byte(updatedTime))

	ogUpdateCount := s.updateCount

	err := tickets.EditTimes(t.Context(), s, r, []string{}, time.Time{}, time.Time{})
	if err == nil {
		t.Fatal("EditTimes should have returned an error")
	}

	if !strings.Contains(err.Error(), "error parsing") {
		t.Errorf("incorrect error returned: %s", err)
	}

	if s.updateCount != ogUpdateCount {
		t.Error("the update endpoint was called when it shouldn't have been")
	}
}

type testTimeClient struct {
	Error       error
	Times       []*api.Time
	createCount int
	updateCount int
	deleteCount int
}

func (c *testTimeClient) GetTimes(_ context.Context, _ *api.TimeQuery) ([]*api.Time, error) {
	return c.Times, c.Error
}

func (c *testTimeClient) CreateTime(_ context.Context, _ *api.Time) error {
	c.createCount++

	return c.Error
}

func (c *testTimeClient) UpdateTime(_ context.Context, _ *api.Time) error {
	c.updateCount++

	return c.Error
}

func (c *testTimeClient) DeleteTime(_ context.Context, _ *api.Time) error {
	c.deleteCount++

	return c.Error
}
