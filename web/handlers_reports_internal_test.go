package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// navMarker is the class that only appears in the site chrome header rendered
// by the "nav" template. A page swapped into <main> via htmx must not carry it,
// or the header doubles.
const navMarker = `class="nav-links"`

// TestReportDetailPartial_OmitsNavHeader guards the doubled-header bug: the
// htmx fragment for a report must contain only the report content, never the
// site header.
func TestReportDetailPartial_OmitsNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports/Weekly", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "report_detail_partial.html", pageData{
		Title:  "Weekly",
		Report: &reports.Report{Name: "Weekly"},
	})

	body := w.Body.String()
	if strings.Contains(body, navMarker) {
		t.Fatalf("partial unexpectedly contains nav header; got %q", body)
	}

	if !strings.Contains(body, "Weekly") {
		t.Fatalf("partial missing report name; got %q", body)
	}
}

// TestReportDetailPage_SingleNavHeader ensures the full page renders the header
// exactly once.
func TestReportDetailPage_SingleNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports/Weekly", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "report_detail_page.html", pageData{
		Title:  "Weekly",
		Report: &reports.Report{Name: "Weekly"},
	})

	body := w.Body.String()
	if n := strings.Count(body, navMarker); n != 1 {
		t.Fatalf("nav header count=%d want 1; got %q", n, body)
	}
}

// TestReportDetailPartial_LineDefinitionInPopover ensures metric, style and
// period weeks are shown in a tap-to-open popover rather than as table columns.
func TestReportDetailPartial_LineDefinitionInPopover(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports/Weekly", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "report_detail_partial.html", pageData{
		Title:  "Weekly",
		Report: &reports.Report{Name: "Weekly"},
		Executed: &reports.Executed{
			Name: "Weekly",
			Entries: []reports.ExecutedEntry{{
				TicketDescription: "Exercise",
				Metric:            "time",
				Style:             "average",
				PeriodWeeks:       4,
				Goal:              3600,
				Value:             1800,
			}},
		},
	})

	body := w.Body.String()

	for _, header := range []string{"<th>Metric</th>", "<th>Style</th>", "<th>Weeks</th>"} {
		if strings.Contains(body, header) {
			t.Errorf("report table unexpectedly contains column %q; got %q", header, body)
		}
	}

	for _, want := range []string{
		`popovertarget="line-info-0"`,
		`style="anchor-name: --line-info-0"`,
		`<dl id="line-info-0" class="line-info-pop" popover style="position-anchor: --line-info-0">`,
		`<dt>Metric</dt><dd>time</dd>`,
		`<dt>Style</dt><dd>average</dd>`,
		`<dt>Weeks</dt><dd>4</dd>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("report row missing %q; got %q", want, body)
		}
	}
}
