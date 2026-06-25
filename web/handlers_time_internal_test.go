package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

// postUpdateTime drives updateTime with a urlencoded body and a path id,
// stashing a userID so userIDFromRequest does not panic. The validation
// branches return before any DB access.
func postUpdateTime(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()

	h := newTestHandlers(t, time.Now)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/times/x",
		strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", uuid.New().String())
	req = req.WithContext(context.WithValue(req.Context(), keys.UserID{}, uuid.New()))
	// The auth/timezone middleware always sets keys.Timezone in production;
	// locFromRequest force-asserts it, so stash UTC here to mirror that and
	// keep parseFormDateTime/formatDateTimeInput round-tripping the same wall
	// clock (so the preserved-value assertion holds).
	req = req.WithContext(context.WithValue(req.Context(), keys.Timezone{}, time.UTC))

	rr := httptest.NewRecorder()
	h.updateTime(rr, req)

	return rr
}

// TestUpdateTime_MissingStartReturns422 verifies a missing started_at yields
// 422 (not 400) with an inline error inside a still-editable row.
func TestUpdateTime_MissingStartReturns422(t *testing.T) {
	t.Parallel()

	rr := postUpdateTime(t, "started_at=&ended_at=")

	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnprocessableEntity)
	}

	if got := rr.Header().Get("X-Inline-Feedback"); got != "1" {
		t.Errorf("X-Inline-Feedback = %q, want %q so HTMX swaps the error in", got, "1")
	}

	body := rr.Body.String()
	if !strings.Contains(body, "started_at is required") {
		t.Errorf("expected inline error message; got %q", body)
	}

	if !strings.Contains(body, `type="datetime-local"`) {
		t.Errorf("expected an editable row in the error response; got %q", body)
	}
}

// TestUpdateTime_EndBeforeStartReturns422 verifies the end<=start branch yields
// 422 with the message and preserves the submitted start value.
func TestUpdateTime_EndBeforeStartReturns422(t *testing.T) {
	t.Parallel()

	rr := postUpdateTime(t, "started_at=2026-06-24T10:00&ended_at=2026-06-24T09:00")

	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnprocessableEntity)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "ended_at must be after started_at") {
		t.Errorf("expected inline error message; got %q", body)
	}

	if !strings.Contains(body, "2026-06-24T10:00") {
		t.Errorf("expected submitted start value preserved in the row; got %q", body)
	}
}
