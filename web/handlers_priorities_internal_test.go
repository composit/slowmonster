package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestBucketByPriorityIgnoresUnprioritised(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 5, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(3)},
		{ID: uuid.New()}, // unprioritised, must not appear
	}

	got := bucketByPriority(tix, now)

	wantP1, wantP3 := 2, 1

	var p1, p3 int

	for _, b := range got {
		switch b.Level {
		case 1:
			p1 = b.Count
		case 3:
			p3 = b.Count
		default:
			t.Errorf("unexpected level %d in bucket result", b.Level)
		}
	}

	if p1 != wantP1 {
		t.Errorf("P1 count = %d, want %d", p1, wantP1)
	}

	if p3 != wantP3 {
		t.Errorf("P3 count = %d, want %d", p3, wantP3)
	}
}

func TestBucketByPriorityResultIsSortedAscending(t *testing.T) {
	t.Parallel()

	now := time.Now()

	int64p := func(n int64) *int64 { return &n }

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(5)},
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(3)},
	}

	got := bucketByPriority(tix, now)

	prev := int64(0)
	for _, b := range got {
		if b.Level <= prev {
			t.Errorf("levels not strictly ascending: %d after %d", b.Level, prev)
		}

		prev = b.Level
	}
}

func TestUnprioritizedTickets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	noSignals := tickets.Ticket{ID: uuid.New()}
	noSignals2 := tickets.Ticket{ID: uuid.New()}
	pastStart := tickets.Ticket{ID: uuid.New(), StartTime: &past}

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)}, // explicit P1, excluded
		{ID: uuid.New(), StartTime: &future},  // unstarted, excluded
		{ID: uuid.New(), Priority: int64p(7)}, // explicit P7, excluded
		noSignals,
		noSignals2,
		pastStart, // started with no priority — now unprioritized
	}

	got := unprioritizedTickets(tix, now)

	want := []uuid.UUID{noSignals.ID, noSignals2.ID, pastStart.ID}

	if len(got) != len(want) {
		t.Fatalf("got %d tickets, want %d", len(got), len(want))
	}

	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d: got %s, want %s", i, got[i].ID, id)
		}
	}
}

func TestUnstartedTickets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	plain := tickets.Ticket{ID: uuid.New(), StartTime: &future}
	prioritized := tickets.Ticket{ID: uuid.New(), StartTime: &future, Priority: int64p(2)}

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)}, // started P1, excluded
		{ID: uuid.New(), StartTime: &past},    // started, excluded
		plain,
		prioritized, // unstarted despite explicit priority
	}

	got := unstartedTickets(tix, now)

	want := []uuid.UUID{plain.ID, prioritized.ID}

	if len(got) != len(want) {
		t.Fatalf("got %d tickets, want %d", len(got), len(want))
	}

	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d: got %s, want %s", i, got[i].ID, id)
		}
	}
}

func TestBucketByPriorityExcludesUnstarted(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	future := now.Add(time.Hour)

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(2), StartTime: &future}, // unstarted, must not count
	}

	got := bucketByPriority(tix, now)

	if len(got) != 1 || got[0].Level != 1 || got[0].Count != 1 {
		t.Errorf("bucketByPriority = %+v, want one P1 bucket with count 1", got)
	}
}

func TestSortPriorityRowsStartThenID(t *testing.T) {
	t.Parallel()

	id := func(b byte) uuid.UUID {
		var u uuid.UUID

		u[0] = b

		return u
	}

	timeAt := func(day int) *time.Time {
		v := time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC)

		return &v
	}

	rows := []priorityRow{
		{Ticket: tickets.Ticket{ID: id(3), StartTime: timeAt(20)}},
		{Ticket: tickets.Ticket{ID: id(4)}}, // no start time — sorts last, after id 1 by ID
		{Ticket: tickets.Ticket{ID: id(1)}}, // no start time — sorts last
		{Ticket: tickets.Ticket{ID: id(2), StartTime: timeAt(10)}},
	}

	sortPriorityRows(rows)

	wantOrder := []byte{2, 3, 1, 4}

	for i, want := range wantOrder {
		if rows[i].Ticket.ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, rows[i].Ticket.ID[0], want)
		}
	}
}

func TestSortPriorityRowsByOrder(t *testing.T) {
	t.Parallel()

	id := func(b byte) uuid.UUID {
		var u uuid.UUID

		u[0] = b

		return u
	}

	ord := func(f float64) *float64 { return &f }

	timeAt := func(day int) *time.Time {
		v := time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC)

		return &v
	}

	rows := []priorityRow{
		{Ticket: tickets.Ticket{ID: id(5), StartTime: timeAt(1)}}, // no order: after ordered rows
		{Ticket: tickets.Ticket{ID: id(1), Order: ord(2)}},
		{Ticket: tickets.Ticket{ID: id(2), Order: ord(1)}},
		{Ticket: tickets.Ticket{ID: id(4)}}, // no order, no start: last, id tiebreak
		{Ticket: tickets.Ticket{ID: id(3)}}, // no order, no start
	}

	sortPriorityRowsByOrder(rows)

	// order asc (2,1), then start_time present (5), then id asc among the rest (3,4).
	wantOrder := []byte{2, 1, 5, 3, 4}

	for i, want := range wantOrder {
		if rows[i].Ticket.ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, rows[i].Ticket.ID[0], want)
		}
	}
}

func TestUnprioritizedPartial_RendersRowsWithBreadcrumbs(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	parent := tickets.Ticket{ID: uuid.New(), Description: "parent ticket"}
	child := tickets.Ticket{ID: uuid.New(), Description: "child ticket"}

	h.render(w, r, "unprioritized_partial.html", pageData{
		Title: "Unprioritized",
		PriorityRows: []priorityRow{
			{Ticket: child, Ancestors: []tickets.Ticket{parent}},
		},
	})

	body := w.Body.String()

	for _, want := range []string{"child ticket", "parent ticket", "/tickets/" + child.ID.String()} {
		if !strings.Contains(body, want) {
			t.Errorf("partial missing %q; got %q", want, body)
		}
	}

	if strings.Contains(body, "No unprioritized tickets.") {
		t.Errorf("empty state rendered despite rows; got %q", body)
	}
}

func TestUnprioritizedSwap_IncludesOOBTitle(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unprioritized_swap", pageData{Title: "Unprioritized"})

	body := w.Body.String()
	if !strings.Contains(body, `hx-swap-oob="true"`) {
		t.Fatalf("swap missing oob title; got %q", body)
	}
}
