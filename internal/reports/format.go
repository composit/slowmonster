package reports

import (
	"fmt"
	"math"
)

const (
	minutesPerHour    = 60
	percentMultiplier = 100
)

// FormatValue renders an executed entry's value using metric+style display rules.
// time/total → "H:MM", time/average → "H:MM/day",
// amount/total → "%.2f",  amount/average → "%.2f/day".
// Unknown metric/style combinations return "".
func FormatValue(metric, style string, value float64) string {
	switch {
	case metric == "time" && style == "total":
		return formatHoursMinutes(value)
	case metric == "time" && style == "average":
		return formatHoursMinutes(value) + "/day"
	case metric == "amount" && style == "total":
		return fmt.Sprintf("%.2f", value)
	case metric == "amount" && style == "average":
		return fmt.Sprintf("%.2f/day", value)
	}

	return ""
}

// FormatGoal renders a goal using the metric's display rules
// (time goals as H:MM, amount goals as %.2f).
func FormatGoal(metric string, goal float64) string {
	if metric == "time" {
		return formatHoursMinutes(goal)
	}

	return fmt.Sprintf("%.2f", goal)
}

// Percent returns value / goal * 100, or +Inf if goal is zero. Used both for
// presentation (FormatPercent) and for sort ordering on the report tables.
func Percent(value, goal float64) float64 {
	if goal == 0 {
		return math.Inf(1)
	}

	return value / goal * percentMultiplier
}

// FormatPercent renders Percent as "X.X%". Returns "" when goal is zero.
func FormatPercent(value, goal float64) string {
	if goal == 0 {
		return ""
	}

	return fmt.Sprintf("%.1f%%", Percent(value, goal))
}

// FormatDelta renders (value-goal) using metric+style display rules,
// preserving sign. Unknown metric/style returns "".
func FormatDelta(metric, style string, value, goal float64) string {
	delta := value - goal

	sign := ""
	if delta < 0 {
		sign = "-"
		delta = -delta
	}

	switch {
	case metric == "time" && style == "total":
		return sign + formatHoursMinutes(delta)
	case metric == "time" && style == "average":
		return sign + formatHoursMinutes(delta) + "/day"
	case metric == "amount" && style == "total":
		return fmt.Sprintf("%s%.2f", sign, delta)
	case metric == "amount" && style == "average":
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
