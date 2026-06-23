package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestBottomNav_ActiveTab verifies the active section gets aria-current="page"
// and the others do not.
func TestBottomNav_ActiveTab(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "bottomnav", pageData{ActiveNav: "reports"})
	body := w.Body.String()

	if !strings.Contains(body, `href="/reports" aria-current="page"`) {
		t.Fatalf("expected Reports tab to be aria-current; got %q", body)
	}

	if got := strings.Count(body, `aria-current="page"`); got != 1 {
		t.Fatalf("expected exactly one current tab, got %d; body=%q", got, body)
	}

	for _, href := range []string{`href="/"`, `href="/reports"`, `href="/priority"`, `href="/search"`} {
		if !strings.Contains(body, href) {
			t.Fatalf("expected nav to contain %s; got %q", href, body)
		}
	}
}

// TestTicketListPage_HighlightsTicketsTab is a thin end-to-end check that a
// full page passes ActiveNav through to the bottom nav.
func TestTicketListPage_HighlightsTicketsTab(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list_page.html", pageData{Title: "Tickets", ActiveNav: "tickets"})
	body := w.Body.String()

	if !strings.Contains(body, `href="/" aria-current="page"`) {
		t.Fatalf("expected Tickets tab current on ticket list page; got %q", body)
	}
}

// TestAccountMenu_HasCSRFAndActions verifies the account sheet keeps the CSRF
// token and exposes Logout, the timezone form, and the account links.
func TestAccountMenu_HasCSRFAndActions(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "account_menu", pageData{})
	body := w.Body.String()

	for _, want := range []string{
		`name="_csrf"`,
		`action="/logout"`,
		`action="/settings/timezone"`,
		`href="/passkeys"`,
		`href="/recovery-codes"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected account menu to contain %q; got %q", want, body)
		}
	}
}

// TestOOBTitle_EmitsSwapAttributes verifies that the oob_title define emits
// an hx-swap-oob element with the expected id and title text, confirming the
// out-of-band header-title mechanism works for HTMX detail swaps.
func TestOOBTitle_EmitsSwapAttributes(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "oob_title", pageData{Title: "My Test Title"})
	body := w.Body.String()

	for _, want := range []string{
		`hx-swap-oob="true"`,
		`id="app-title"`,
		`My Test Title`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected oob_title output to contain %q; got %q", want, body)
		}
	}
}
