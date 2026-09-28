package reports_test

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
)

func allCombinationsReport() *api.ExecutedReport {
	generated := time.Date(2026, 4, 28, 14, 30, 0, 0, time.UTC)

	return &api.ExecutedReport{
		Name:        "weekly-review",
		GeneratedAt: generated.UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-0000a1b2c3d4",
				TicketDescription: "Tckt-1",
				Metric:            "time",
				Style:             "total",
				PeriodWeeks:       4,
				Goal:              360000,
				Value:             315000,
				Today:             5400,
			},
			{
				TicketId:          "00000000-0000-0000-0000-0000e5f6a7b8",
				TicketDescription: "Tckt-2",
				Metric:            "time",
				Style:             "average",
				PeriodWeeks:       1,
				Goal:              10800,
				Value:             8100,
				Today:             3600,
			},
			{
				TicketId:          "00000000-0000-0000-0000-0000c9d0e1f2",
				TicketDescription: "Tckt-3",
				Metric:            "amount",
				Style:             "total",
				PeriodWeeks:       52,
				Goal:              1000,
				Value:             425.5,
				Today:             12.25,
			},
			{
				TicketId:          "00000000-0000-0000-0000-00003344aabb",
				TicketDescription: "Tckt-4",
				Metric:            "amount",
				Style:             "average",
				PeriodWeeks:       1,
				Goal:              20,
				Value:             12.5,
				Today:             7,
			},
		},
	}
}

func TestRenderMarkdownAllCombinations(t *testing.T) {
	t.Parallel()

	got := string(reports.RenderMarkdown(allCombinationsReport(), time.UTC))

	wantSubstrings := []string{
		"# weekly-review",
		"_Generated 2026-04-28T14:30:00Z_",
		"| Ticket | Metric | Style | Weeks | Value | Today | Goal | % | Δ |",
		"Tckt-1 (a1b2c3d4)",
		"| time | total | 4 | 87:30 | 1:30 | 100:00 | 87.5% | -12:30 |",
		"Tckt-2 (e5f6a7b8)",
		"| time | average | 1 | 2:15/day | 1:00 | 3:00 | 75.0% | -0:45/day |",
		"Tckt-3 (c9d0e1f2)",
		"| amount | total | 52 | 425.50 | 12.25 | 1000.00 | 42.5% | -574.50 |",
		"Tckt-4 (3344aabb)",
		"| amount | average | 1 | 12.50/day | 7.00 | 20.00 | 62.5% | -7.50/day |",
	}

	for _, want := range wantSubstrings {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\nfull output:\n%s", want, got)
		}
	}
}

func TestRenderMarkdownEscapesPipes(t *testing.T) {
	t.Parallel()

	exec := &api.ExecutedReport{
		Name:        "r",
		GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-000011111111",
				TicketDescription: "build a|b",
				Metric:            "time",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              3600,
				Value:             0,
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	if !strings.Contains(got, `build a\|b (11111111)`) {
		t.Errorf("expected escaped pipe in output:\n%s", got)
	}
}

func TestRenderMarkdownPositiveDelta(t *testing.T) {
	t.Parallel()

	exec := &api.ExecutedReport{
		Name:        "r",
		GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-000022222222",
				TicketDescription: "Tckt",
				Metric:            "amount",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              10,
				Value:             15,
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	if !strings.Contains(got, "| 15.00 | 0.00 | 10.00 | 150.0% | 5.00 |") {
		t.Errorf("expected unsigned positive delta:\n%s", got)
	}
}

func TestRenderMarkdownSortsByPercentAscending(t *testing.T) {
	t.Parallel()

	exec := &api.ExecutedReport{
		Name:        "r",
		GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-000000000001",
				TicketDescription: "high",
				Metric:            "amount",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              10,
				Value:             9, // 90%
			},
			{
				TicketId:          "00000000-0000-0000-0000-000000000002",
				TicketDescription: "low",
				Metric:            "amount",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              10,
				Value:             1, // 10%
			},
			{
				TicketId:          "00000000-0000-0000-0000-000000000003",
				TicketDescription: "nogoal",
				Metric:            "amount",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              0,
				Value:             5,
			},
			{
				TicketId:          "00000000-0000-0000-0000-000000000004",
				TicketDescription: "mid",
				Metric:            "amount",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              10,
				Value:             5, // 50%
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	low := strings.Index(got, "low (")
	mid := strings.Index(got, "mid (")
	high := strings.Index(got, "high (")
	nogoal := strings.Index(got, "nogoal (")

	if low >= mid || mid >= high || high >= nogoal {
		t.Errorf("expected ascending percent order (low, mid, high, nogoal), got:\n%s", got)
	}
}

func TestRenderMarkdownRoundsMinutes(t *testing.T) {
	t.Parallel()

	exec := &api.ExecutedReport{
		Name:        "r",
		GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-000033333333",
				TicketDescription: "Tckt",
				Metric:            "time",
				Style:             "total",
				PeriodWeeks:       1,
				Goal:              0,
				Value:             8099.9964, // morally 2:15
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	if !strings.Contains(got, "| 2:15 |") {
		t.Errorf("expected rounded minutes \"2:15\", got:\n%s", got)
	}
}
