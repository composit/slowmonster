package tickets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

var errRangeBoom = errors.New("boom")

type rangeTimeClient struct {
	err   error
	query *api.TimeQuery
	times []*api.Time
}

func (c *rangeTimeClient) GetTimes(_ context.Context, q *api.TimeQuery) ([]*api.Time, error) {
	c.query = q

	return c.times, c.err
}

func (c *rangeTimeClient) CreateTime(_ context.Context, _ *api.Time) error { return nil }

func (c *rangeTimeClient) UpdateTime(_ context.Context, _ *api.Time) error { return nil }

func (c *rangeTimeClient) DeleteTime(_ context.Context, _ *api.Time) error { return nil }

func TestListTimesRangeQueryBounds(t *testing.T) {
	t.Parallel()

	c := &rangeTimeClient{}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2020, 3, 8, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, &until); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	if got := c.query.GetStartedAfter(); got != since.UnixNano() {
		t.Errorf("StartedAfter = %d, want %d", got, since.UnixNano())
	}

	if got := c.query.GetStartedBefore(); got != until.UnixNano() {
		t.Errorf("StartedBefore = %d, want %d", got, until.UnixNano())
	}
}

func TestListTimesRangeNilUntil(t *testing.T) {
	t.Parallel()

	c := &rangeTimeClient{}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	if got := c.query.GetStartedBefore(); got != 0 {
		t.Errorf("StartedBefore = %d, want 0 (unset)", got)
	}
}

func TestListTimesRangeSortsDescending(t *testing.T) {
	t.Parallel()

	day := 24 * time.Hour
	base := time.Date(2020, 3, 2, 9, 0, 0, 0, time.UTC)
	c := &rangeTimeClient{times: []*api.Time{
		{Id: "1", Description: "oldest", StartedAt: base.UnixNano(), EndedAt: base.Add(time.Hour).UnixNano()},
		{Id: "3", Description: "newest", StartedAt: base.Add(2 * day).UnixNano(), EndedAt: base.Add(2*day + time.Hour).UnixNano()},
		{Id: "2", Description: "middle", StartedAt: base.Add(day).UnixNano(), EndedAt: base.Add(day + time.Hour).UnixNano()},
	}}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	out := u.Output()

	newest := strings.Index(out, "newest")
	middle := strings.Index(out, "middle")
	oldest := strings.Index(out, "oldest")

	if newest == -1 || middle == -1 || oldest == -1 {
		t.Fatalf("output missing entries; got %q", out)
	}

	if newest >= middle || middle >= oldest {
		t.Errorf("output not in descending started_at order; got %q", out)
	}
}

func TestListTimesRangeRendersEndedAndRunning(t *testing.T) {
	t.Parallel()

	start := time.Date(2020, 3, 2, 9, 0, 0, 0, time.UTC)
	c := &rangeTimeClient{times: []*api.Time{
		{Id: "1", Description: "done work", StartedAt: start.UnixNano(), EndedAt: start.Add(90 * time.Minute).UnixNano()},
		{Id: "2", Description: "ongoing work", StartedAt: start.Add(time.Hour).UnixNano()},
	}}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	if err := tickets.ListTimesRange(t.Context(), c, u, &since, nil); err != nil {
		t.Fatalf("ListTimesRange() error = %v", err)
	}

	out := u.Output()

	if !strings.Contains(out, "Ended:") {
		t.Errorf("output missing Ended line; got %q", out)
	}

	if !strings.Contains(out, "(1h30m0s)") {
		t.Errorf("output missing duration; got %q", out)
	}

	if !strings.Contains(out, "(running)") {
		t.Errorf("output missing running marker; got %q", out)
	}
}

func TestListTimesRangeAPIError(t *testing.T) {
	t.Parallel()

	c := &rangeTimeClient{err: errRangeBoom}
	u := testhelper.NewReturner()
	since := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)

	err := tickets.ListTimesRange(t.Context(), c, u, &since, nil)
	if err == nil {
		t.Fatal("ListTimesRange() error = nil, want error")
	}

	if !errors.Is(err, errRangeBoom) {
		t.Errorf("error %v does not wrap %v", err, errRangeBoom)
	}
}
