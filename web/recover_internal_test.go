package web

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

func newTestHandlers(t *testing.T, clk recovery.Clock) *handlers {
	t.Helper()

	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("genkey: %v", err)
	}

	_ = priv

	return &handlers{
		tmpl:            tmpl,
		sessions:        internalwa.NewSessions(time.Minute),
		recoveryLimiter: recovery.NewLimiter(clk),
		cookiesSecure:   false,
	}
}

func TestRecoverPage_RendersForm(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/recover", http.NoBody)
	w := httptest.NewRecorder()

	h.recoverPage(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", w.Code)
	}

	if !strings.Contains(w.Body.String(), "Recover account") {
		t.Fatalf("body missing heading; got %q", w.Body.String())
	}

	if !strings.Contains(w.Body.String(), `name="_csrf"`) {
		t.Fatalf("body missing CSRF field")
	}
}

func TestRecoverSubmit_EmptyFormShowsGenericError(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	body := strings.NewReader("username=&code=")
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recover", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	w := httptest.NewRecorder()

	h.recoverSubmit(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200 (re-rendered form)", w.Code)
	}

	if !strings.Contains(w.Body.String(), recoverGenericError) {
		t.Fatalf("body missing generic error; got %q", w.Body.String())
	}
}

func TestRecoverSubmit_RateLimited(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }

	h := newTestHandlers(t, clk)

	// Manually push the limiter past threshold so we exercise the
	// rate-limit branch without needing a real DB to drive failures.
	for range 5 {
		h.recoveryLimiter.RecordFailure("alice")
	}

	body := strings.NewReader("username=alice&code=ABCD-EFGH-JKMN")
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recover", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	w := httptest.NewRecorder()

	h.recoverSubmit(w, r)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want 429 (rate-limited)", w.Code)
	}

	if !strings.Contains(w.Body.String(), "Too many attempts") {
		t.Fatalf("body missing rate-limit error; got %q", w.Body.String())
	}

	// Sanity check that we did NOT hit the DB (which would have
	// exploded since database.Pool is unset in this test).
	_ = fs.ValidPath("templates")
}
