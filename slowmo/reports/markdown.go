// Package reports renders report data for the slowmo CLI.
package reports

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

const (
	shortIDLen     = 8
	minutesPerHour = 60
)

// RenderMarkdown converts an ExecutedReport into a Markdown document.
func RenderMarkdown(r *api.ExecutedReport, loc *time.Location) []byte {
	var b bytes.Buffer

	fmt.Fprintf(&b, "# %s\n\n", r.GetName())

	generated := time.Unix(0, r.GetGeneratedAt()).In(loc)
	fmt.Fprintf(&b, "_Generated %s_\n\n", generated.Format(time.RFC3339))

	fmt.Fprintln(&b, "| Ticket | Metric | Style | Weeks | Value | Goal | % | Δ |")
	fmt.Fprintln(&b, "|--------|--------|-------|-------|-------|------|---|---|")

	entries := append([]*api.ExecutedEntry(nil), r.GetEntries()...)
	sort.SliceStable(entries, func(i, j int) bool {
		return percent(entries[i]) < percent(entries[j])
	})

	for _, e := range entries {
		fmt.Fprintf(&b, "| %s | %s | %s | %d | %s | %s | %s | %s |\n",
			ticketCell(e),
			e.GetMetric(),
			e.GetStyle(),
			e.GetPeriodWeeks(),
			valueCell(e),
			goalCell(e),
			percentCell(e),
			deltaCell(e),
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

func valueCell(e *api.ExecutedEntry) string {
	switch {
	case e.GetMetric() == "time" && e.GetStyle() == "total":
		return formatHoursMinutes(e.GetValue())
	case e.GetMetric() == "time" && e.GetStyle() == "average":
		return formatHoursMinutes(e.GetValue()) + "/day"
	case e.GetMetric() == "amount" && e.GetStyle() == "total":
		return fmt.Sprintf("%.2f", e.GetValue())
	case e.GetMetric() == "amount" && e.GetStyle() == "average":
		return fmt.Sprintf("%.2f/day", e.GetValue())
	}

	return ""
}

func goalCell(e *api.ExecutedEntry) string {
	if e.GetMetric() == "time" {
		return formatHoursMinutes(e.GetGoal())
	}

	return fmt.Sprintf("%.2f", e.GetGoal())
}

func percentCell(e *api.ExecutedEntry) string {
	if e.GetGoal() == 0 {
		return ""
	}

	return fmt.Sprintf("%.1f%%", percent(e))
}

func percent(e *api.ExecutedEntry) float64 {
	goal := e.GetGoal()
	if goal == 0 {
		return math.Inf(1)
	}

	return e.GetValue() / goal * 100
}

func deltaCell(e *api.ExecutedEntry) string {
	delta := e.GetValue() - e.GetGoal()

	sign := ""
	if delta < 0 {
		sign = "-"
		delta = -delta
	}

	switch {
	case e.GetMetric() == "time" && e.GetStyle() == "total":
		return sign + formatHoursMinutes(delta)
	case e.GetMetric() == "time" && e.GetStyle() == "average":
		return sign + formatHoursMinutes(delta) + "/day"
	case e.GetMetric() == "amount" && e.GetStyle() == "total":
		return fmt.Sprintf("%s%.2f", sign, delta)
	case e.GetMetric() == "amount" && e.GetStyle() == "average":
		return fmt.Sprintf("%s%.2f/day", sign, delta)
	}

	return ""
}

func formatHoursMinutes(hours float64) string {
	totalMinutes := int(math.Round(hours * minutesPerHour))
	h := totalMinutes / minutesPerHour
	m := totalMinutes % minutesPerHour

	return fmt.Sprintf("%d:%02d", h, m)
}
