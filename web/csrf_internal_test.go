package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSRFTokenGeneration(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	tok := ensureCSRFToken(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))

	if len(tok) < 32 {
		t.Fatalf("CSRF token too short: %d", len(tok))
	}

	if !strings.Contains(rec.Header().Get("Set-Cookie"), csrfCookieName+"=") {
		t.Fatalf("expected Set-Cookie for %s, got %s", csrfCookieName, rec.Header().Get("Set-Cookie"))
	}
}

func TestCSRFTokenReusedFromCookie(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "abc123def456ghi789jkl012mno345pq"})

	rec := httptest.NewRecorder()
	tok := ensureCSRFToken(rec, req)

	if tok != "abc123def456ghi789jkl012mno345pq" {
		t.Fatalf("expected existing cookie reused, got %s", tok)
	}

	if rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("did not expect new Set-Cookie when cookie already present")
	}
}

func TestCSRFVerifyAcceptsHeader(t *testing.T) {
	t.Parallel()

	const token = "abc123def456ghi789jkl012mno345pq"

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", http.NoBody)
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})
	req.Header.Set("X-Csrf-Token", token)

	if !verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to accept matching header")
	}
}

func TestCSRFVerifyAcceptsFormField(t *testing.T) {
	t.Parallel()

	const token = "abc123def456ghi789jkl012mno345pq"

	body := strings.NewReader("_csrf=" + token)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})

	if !verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to accept matching form field")
	}
}

func TestCSRFVerifyRejectsMismatch(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", http.NoBody)
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "expected"})
	req.Header.Set("X-Csrf-Token", "wrong")

	if verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to reject mismatched token")
	}
}

func TestCSRFVerifyRejectsMissingCookie(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", http.NoBody)
	req.Header.Set("X-Csrf-Token", "anything")

	if verifyCSRF(req) {
		t.Fatal("expected verifyCSRF to reject when cookie missing")
	}
}
