package invoice_test

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/invoice"
)

func TestRenderTextIncludesHeaderPeriodAndLines(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	start := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)
	end := time.Date(2025, time.April, 1, 0, 0, 0, 0, loc)

	inv := &api.Invoice{
		TicketId:          "00000000-0000-0000-0000-000000000001",
		TicketDescription: "client X",
		PeriodStart:       start.UnixNano(),
		PeriodEnd:         end.UnixNano(),
		Lines: []*api.InvoiceLine{
			{TicketId: "00000000-0000-0000-0000-000000000002", TicketDescription: "design", TimeHours: 4.5, AmountTotal: 200.0},
			{TicketId: "00000000-0000-0000-0000-000000000003", TicketDescription: "implementation", TimeHours: 10.25, AmountTotal: 0},
		},
	}

	got := string(invoice.RenderText(inv, loc))

	mustContain := []string{
		"client X",
		"2025-03-01",
		"2025-03-31",
		"design",
		"4.50",
		"200.00",
		"implementation",
		"10.25",
		"TOTAL",
		"14.75",
	}

	for _, want := range mustContain {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, got)
		}
	}
}

func TestRenderTextEmptyLinesShowsZeroTotal(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	start := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)
	end := time.Date(2025, time.April, 1, 0, 0, 0, 0, loc)

	inv := &api.Invoice{
		TicketId:          "00000000-0000-0000-0000-000000000001",
		TicketDescription: "client Y",
		PeriodStart:       start.UnixNano(),
		PeriodEnd:         end.UnixNano(),
	}

	got := string(invoice.RenderText(inv, loc))

	if !strings.Contains(got, "TOTAL") {
		t.Errorf("output missing TOTAL\n%s", got)
	}

	if !strings.Contains(got, "0.00") {
		t.Errorf("output missing 0.00 totals\n%s", got)
	}
}
