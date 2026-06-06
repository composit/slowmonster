package web

import (
	"html/template"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// dateLayout is the calendar-date display format used by formatDate.
const dateLayout = "Jan 2, 2006"

// dateTimeLayout is the wall-clock display format used by formatDateTime.
const dateTimeLayout = "Jan 2, 2006 3:04 PM"

// dateInputLayout matches the value format of <input type="date">.
const dateInputLayout = "2006-01-02"

// dateTimeInputLayout matches the value format of <input type="datetime-local">.
const dateTimeInputLayout = "2006-01-02T15:04"

// dictPairSize is the number of arguments consumed per key/value pair by the
// "dict" template helper.
const dictPairSize = 2

// shortIDLength is the number of trailing characters retained by the "shortID"
// template helper.
const shortIDLength = 8

// templateFuncs is registered at parse time. The four format funcs here are
// stubs returning empty strings — they exist so templates parse outside of a
// request. Per-request rendering shadows them via timezoneAwareFuncs.
func templateFuncs() template.FuncMap {
	stub := func(*time.Time) string { return "" }

	return template.FuncMap{
		"dict": func(values ...any) map[string]any {
			if len(values)%dictPairSize != 0 {
				return nil
			}

			m := make(map[string]any, len(values)/dictPairSize)

			for i := 0; i < len(values); i += dictPairSize {
				key, ok := values[i].(string)
				if !ok {
					continue
				}

				m[key] = values[i+1]
			}

			return m
		},
		"formatDate":          stub,
		"formatDateTime":      stub,
		"formatDateInput":     stub,
		"formatDateTimeInput": stub,
		"deref": func(s *string) string {
			if s == nil {
				return ""
			}

			return *s
		},
		"shortID": func(id string) string {
			if len(id) >= shortIDLength {
				return id[len(id)-shortIDLength:]
			}

			return id
		},
		"isOpen": func(t *time.Time) bool {
			return t == nil
		},
		"formatValue":   reports.FormatValue,
		"formatGoal":    reports.FormatGoal,
		"formatPercent": reports.FormatPercent,
		"formatDelta":   reports.FormatDelta,
	}
}

// timezoneAwareFuncs returns a FuncMap that overrides the four format funcs
// with versions that convert the input time into loc before formatting. Bind
// per-request with template.Clone().Funcs(timezoneAwareFuncs(loc)).
func timezoneAwareFuncs(loc *time.Location) template.FuncMap {
	format := func(layout string) func(*time.Time) string {
		return func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.In(loc).Format(layout)
		}
	}

	return template.FuncMap{
		"formatDate":          format(dateLayout),
		"formatDateTime":      format(dateTimeLayout),
		"formatDateInput":     format(dateInputLayout),
		"formatDateTimeInput": format(dateTimeInputLayout),
	}
}
