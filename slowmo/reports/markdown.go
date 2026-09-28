// Package reports renders report data for the slowmo CLI.
package reports

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	internalreports "git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

const shortIDLen = 8

// RenderMarkdown converts an ExecutedReport into a Markdown document.
func RenderMarkdown(r *api.ExecutedReport, loc *time.Location) []byte {
	var b bytes.Buffer

	fmt.Fprintf(&b, "# %s\n\n", r.GetName())

	generated := time.Unix(0, r.GetGeneratedAt()).In(loc)
	fmt.Fprintf(&b, "_Generated %s_\n\n", generated.Format(time.RFC3339))

	fmt.Fprintln(&b, "| Ticket | Metric | Style | Weeks | Value | Today | Goal | % | Δ |")
	fmt.Fprintln(&b, "|--------|--------|-------|-------|-------|-------|------|---|---|")

	entries := append([]*api.ExecutedEntry(nil), r.GetEntries()...)
	sort.SliceStable(entries, func(i, j int) bool {
		return internalreports.Percent(entries[i].GetValue(), entries[i].GetGoal()) <
			internalreports.Percent(entries[j].GetValue(), entries[j].GetGoal())
	})

	for _, e := range entries {
		fmt.Fprintf(
			&b, "| %s | %s | %s | %d | %s | %s | %s | %s | %s |\n",
			ticketCell(e),
			e.GetMetric(),
			e.GetStyle(),
			e.GetPeriodWeeks(),
			internalreports.FormatValue(e.GetMetric(), e.GetStyle(), e.GetValue()),
			internalreports.FormatToday(e.GetMetric(), e.GetToday()),
			internalreports.FormatGoal(e.GetMetric(), e.GetGoal()),
			internalreports.FormatPercent(e.GetValue(), e.GetGoal()),
			internalreports.FormatDelta(e.GetMetric(), e.GetStyle(), e.GetValue(), e.GetGoal()),
		)
	}

	return b.Bytes()
}

func ticketCell(e *api.ExecutedEntry) string {
	desc := strings.ReplaceAll(e.GetTicketDescription(), "|", `\|`)

	return fmt.Sprintf("%s (%s)", desc, shortID(e.GetTicketId()))
}

func shortID(full string) string {
	if len(full) < shortIDLen {
		return full
	}

	return full[len(full)-shortIDLen:]
}
