package web

import (
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// nyLoc loads the America/New_York location used by the timezone-formatting tests.
func nyLoc(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	return loc
}

func TestTimezoneAwareFormatDateTime(t *testing.T) {
	t.Parallel()

	// 2026-04-29 18:00:00 UTC == 2026-04-29 14:00 EDT (NY)
	instant := time.Date(2026, 4, 29, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		loc  *time.Location
		want string
	}{
		{"UTC formats in UTC", time.UTC, "Apr 29, 2026 6:00 PM"},
		{"NY formats in EDT", nyLoc(t), "Apr 29, 2026 2:00 PM"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			funcs := timezoneAwareFuncs(tc.loc)

			fn, ok := funcs["formatDateTime"].(func(*time.Time) string)
			if !ok {
				t.Fatalf("formatDateTime not registered or wrong signature")
			}

			got := fn(&instant)
			if got != tc.want {
				t.Fatalf("formatDateTime = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTimezoneAwareFormatHandlesNil(t *testing.T) {
	t.Parallel()

	funcs := timezoneAwareFuncs(time.UTC)

	for _, key := range []string{"formatDate", "formatDateTime", "formatDateInput", "formatDateTimeInput"} {
		fn, ok := funcs[key].(func(*time.Time) string)
		if !ok {
			t.Fatalf("%s not registered or wrong signature", key)
		}

		if got := fn(nil); got != "" {
			t.Fatalf("%s(nil) = %q, want empty string", key, got)
		}
	}
}

func TestTimezoneAwareFormatDateInputUsesLocalCalendarDay(t *testing.T) {
	t.Parallel()

	// 2026-04-30 03:00:00 UTC == 2026-04-29 23:00 in NY.
	// formatDateInput must reflect the user's calendar day, not UTC's.
	instant := time.Date(2026, 4, 30, 3, 0, 0, 0, time.UTC)

	funcs := timezoneAwareFuncs(nyLoc(t))

	fn, ok := funcs["formatDateInput"].(func(*time.Time) string)
	if !ok {
		t.Fatalf("formatDateInput not registered or wrong signature")
	}

	got := fn(&instant)
	if !strings.HasPrefix(got, "2026-04-29") {
		t.Fatalf("formatDateInput = %q, want prefix 2026-04-29", got)
	}
}

func TestRenderWithLocAppliesUserTimezone(t *testing.T) {
	t.Parallel()

	instant := time.Date(2026, 4, 29, 18, 0, 0, 0, time.UTC)
	startedAt := instant

	tests := []struct {
		name string
		loc  *time.Location
		want string
	}{
		{"UTC formats in UTC", time.UTC, "Apr 29, 2026 6:00 PM"},
		{"NY formats in EDT", nyLoc(t), "Apr 29, 2026 2:00 PM"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmpl := template.Must(template.New("").Funcs(templateFuncs()).Parse(
				`{{define "x"}}{{formatDateTime .Time.StartedAt}}{{end}}`,
			))

			h := &handlers{tmpl: tmpl}

			rr := httptest.NewRecorder()
			h.renderWithLoc(t.Context(), rr, "x", pageData{
				Time: &tickets.Time{StartedAt: &startedAt},
			}, tc.loc, true)

			if got := rr.Body.String(); got != tc.want {
				t.Fatalf("renderWithLoc output = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderWithLocAutoDetectScriptToggle(t *testing.T) {
	t.Parallel()

	tmpl := template.Must(template.New("").Funcs(templateFuncs()).Parse(
		`{{define "x"}}{{if not .TimezoneIsSet}}AUTO{{else}}MANUAL{{end}}{{end}}`,
	))

	h := &handlers{tmpl: tmpl}

	for _, tc := range []struct {
		name  string
		want  string
		isSet bool
	}{
		{name: "auto-detect emits when not set", isSet: false, want: "AUTO"},
		{name: "auto-detect omitted when set", isSet: true, want: "MANUAL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rr := httptest.NewRecorder()
			h.renderWithLoc(t.Context(), rr, "x", pageData{}, time.UTC, tc.isSet)

			if got := rr.Body.String(); got != tc.want {
				t.Fatalf("got = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunningBannerEmptyRendersNothing(t *testing.T) {
	t.Parallel()

	tmpl := template.Must(template.New("").Funcs(templateFuncs()).
		ParseFS(templateFS, "templates/running_banner.html"))

	h := &handlers{tmpl: tmpl}

	rr := httptest.NewRecorder()
	h.renderWithLoc(t.Context(), rr, "running_banner", pageData{RunningTimers: nil}, time.UTC, true)

	if got := strings.TrimSpace(rr.Body.String()); got != "" {
		t.Fatalf("running_banner with no timers = %q, want empty", got)
	}
}

func TestFormatBuildTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "valid RFC3339", input: "2026-07-29T18:04:11Z", want: "2026-07-29 18:04 UTC"},
		{name: "non-UTC offset is normalized", input: "2026-07-29T20:04:11+02:00", want: "2026-07-29 18:04 UTC"},
		{name: "empty", input: "", want: ""},
		{name: "garbage", input: "not-a-time", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := formatBuildTime(tt.input); got != tt.want {
				t.Errorf("formatBuildTime(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRunningBannerPopulatedRendersRows(t *testing.T) {
	t.Parallel()

	tmpl := template.Must(template.New("").Funcs(templateFuncs()).
		ParseFS(templateFS, "templates/running_banner.html"))

	h := &handlers{tmpl: tmpl}

	startA := time.Date(2026, 4, 30, 14, 0, 0, 0, time.UTC)
	startB := time.Date(2026, 4, 30, 15, 30, 0, 0, time.UTC)
	ticketA := uuid.New()
	ticketB := uuid.New()

	data := pageData{RunningTimers: []tickets.Time{
		{ID: uuid.New(), TicketID: ticketA, Description: "Write design doc", StartedAt: &startA},
		{ID: uuid.New(), TicketID: ticketB, Description: "Review PR", StartedAt: &startB},
	}}

	rr := httptest.NewRecorder()
	h.renderWithLoc(t.Context(), rr, "running_banner", data, time.UTC, true)

	body := rr.Body.String()

	wantSubs := []string{
		`id="running-banner"`,
		`href="/tickets/` + ticketA.String() + `"`,
		`href="/tickets/` + ticketB.String() + `"`,
		`Write design doc`,
		`Review PR`,
		`since Apr 30, 2026 2:00 PM`,
		`since Apr 30, 2026 3:30 PM`,
		`hx-post="/tickets/` + ticketA.String() + `/stop"`,
		`hx-post="/tickets/` + ticketB.String() + `/stop"`,
		`hx-target="#running-banner"`,
		`>Stop</button>`,
	}

	for _, s := range wantSubs {
		if !strings.Contains(body, s) {
			t.Errorf("running_banner body missing %q\nbody:\n%s", s, body)
		}
	}
}
