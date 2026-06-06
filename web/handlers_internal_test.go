package web

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

func TestParseFormDateTime(t *testing.T) {
	t.Parallel()

	ny := nyLoc(t)

	tests := []struct {
		loc     *time.Location
		name    string
		in      string
		wantUTC string
		wantNil bool
	}{
		{name: "empty returns nil", in: "", loc: time.UTC, wantNil: true, wantUTC: ""},
		{name: "invalid returns nil", in: "not-a-date", loc: time.UTC, wantNil: true, wantUTC: ""},
		{
			name:    "UTC interpretation",
			in:      "2026-04-29T15:00",
			loc:     time.UTC,
			wantUTC: "2026-04-29T15:00:00Z",
		},
		{
			name:    "NY interpretation (EDT, UTC-4)",
			in:      "2026-04-29T15:00",
			loc:     ny,
			wantUTC: "2026-04-29T19:00:00Z",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := parseFormDateTime(tc.in, tc.loc)
			if (got == nil) != tc.wantNil {
				t.Fatalf("parseFormDateTime nil = %v, want %v", got == nil, tc.wantNil)
			}

			if tc.wantNil {
				return
			}

			gotUTC := got.UTC().Format(time.RFC3339)
			if gotUTC != tc.wantUTC {
				t.Fatalf("parseFormDateTime = %s, want %s", gotUTC, tc.wantUTC)
			}
		})
	}
}

func TestParseFormFloat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		in     string
		want   float64
		wantOK bool
	}{
		{"empty string returns zero ok=false", "", 0, false},
		{"valid integer", "42", 42, true},
		{"valid decimal", "3.14", 3.14, true},
		{"valid negative", "-7.5", -7.5, true},
		{"valid zero", "0", 0, true},
		{"invalid garbage", "abc", 0, false},
		{"invalid mixed", "12abc", 0, false},
		{"infinity rejected", "inf", 0, false},
		{"NaN rejected", "NaN", 0, false},
		{"scientific notation accepted", "1e5", 100000, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := parseFormFloat(tc.in)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}

			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("got = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestSetTimezoneInvalidReturns400 verifies that submitting an unrecognized IANA
// name returns 400 without touching the database.
//
// NOTE: the happy-path (valid timezone → DB write → footer re-render) requires
// DB integration test infrastructure that does not yet exist in this codebase.
// When that infrastructure is added, cover:
//   - valid IANA name persists and returns the rendered footer (HTMX request)
//   - valid IANA name returns 303 to Referer (non-HTMX request)
func TestSetTimezoneInvalidReturns400(t *testing.T) {
	t.Parallel()

	h := &handlers{}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/settings/timezone",
		strings.NewReader("timezone=Mars/Olympus_Mons"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Stash a userID on the context so userIDFromRequest doesn't panic; the
	// invalid-zone path returns 400 before we ever read it, but the call is
	// inlined at the top of the handler.
	ctx := context.WithValue(req.Context(), keys.UserID{}, uuid.New())
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	h.setTimezone(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestSafeNext(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"":                         "/",
		"/":                        "/",
		"/activate?code=AAAA-BBBB": "/activate?code=AAAA-BBBB",
		"//evil.example/x":         "/",
		"https://evil.example/x":   "/",
		"javascript:alert(1)":      "/",
	}

	for in, want := range cases {
		if got := safeNext(in); got != want {
			t.Fatalf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	h := &handlers{}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody)
	w := httptest.NewRecorder()

	h.healthz(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	if got := strings.TrimSpace(w.Body.String()); got != "ok" {
		t.Errorf("body = %q, want %q", got, "ok")
	}
}
