package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestPageTemplatesEmbedCSRFToken guards against full-page templates that
// include the shared "head"/"nav" blocks without passing the pipeline dot.
// Without the dot, {{.CSRFToken}} renders empty, so the <head> meta tag the
// htmx configRequest hook reads carries no token — and because <head> is loaded
// once and never replaced on htmx swaps, every mutation from such a page (and
// any page htmx-navigated to from it) fails with "CSRF token invalid or
// missing" until a full refresh.
func TestPageTemplatesEmbedCSRFToken(t *testing.T) {
	t.Parallel()

	// Previously-broken pages plus a known-good control that already passes
	// the dot. All must embed the freshly minted token in the head meta tag.
	pages := []string{
		"priority_page.html",
		"priorities_list_page.html",
		"reports_list_page.html",
		"ticket_list_page.html",
	}

	for _, name := range pages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandlers(t, time.Now)

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
			w := httptest.NewRecorder()

			h.render(w, r, name, pageData{})

			// render mints a token and sets it in the Set-Cookie header.
			var token string

			for _, c := range w.Result().Cookies() {
				if c.Name == csrfCookieName {
					token = c.Value
				}
			}

			if token == "" {
				t.Fatalf("%s: no %s cookie was set", name, csrfCookieName)
			}

			want := `<meta name="csrf-token" content="` + token + `">`
			if !strings.Contains(w.Body.String(), want) {
				t.Fatalf("%s: page must embed the CSRF token in its head meta tag.\nwant substring: %s\nbody:\n%s", name, want, w.Body.String())
			}
		})
	}
}

// TestTimezoneAutoDetectIncludesCSRFToken ensures the first-load timezone
// auto-detection POST carries the CSRF token. Without it, csrfMiddleware
// rejects the request with 403 and the user's timezone is never saved.
func TestTimezoneAutoDetectIncludesCSRFToken(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	// TimezoneIsSet defaults to false (no flag in context), so the auto-detect
	// script renders.
	h.render(w, r, "ticket_list_page.html", pageData{})

	var token string

	for _, c := range w.Result().Cookies() {
		if c.Name == csrfCookieName {
			token = c.Value
		}
	}

	if token == "" {
		t.Fatal("no csrf cookie was set")
	}

	body := w.Body.String()

	if !strings.Contains(body, "/settings/timezone") {
		t.Fatalf("auto-detect script should render when timezone is unset; body:\n%s", body)
	}

	want := `fd.append('_csrf', '` + token + `')`
	if !strings.Contains(body, want) {
		t.Fatalf("timezone auto-detect POST must include the CSRF token.\nwant substring: %s\nbody:\n%s", want, body)
	}
}
