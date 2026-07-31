package logging_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
)

func TestContextHandlerAddsRequestScopedAttrs(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	logger := slog.New(logging.NewContextHandler(slog.NewTextHandler(&buf, nil)))

	userID := uuid.New()
	reqID := keys.GenerateRequestID()

	ctx := context.WithValue(t.Context(), keys.UserID{}, userID)
	ctx = context.WithValue(ctx, keys.RequestID{}, reqID)

	logger.InfoContext(ctx, "hello")

	out := buf.String()
	if !strings.Contains(out, "request_id="+reqID) {
		t.Errorf("output missing request_id %q: %s", reqID, out)
	}

	if !strings.Contains(out, "user_id="+userID.String()) {
		t.Errorf("output missing user_id %q: %s", userID.String(), out)
	}
}

func TestContextHandlerEmptyContext(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	logger := slog.New(logging.NewContextHandler(slog.NewTextHandler(&buf, nil)))

	logger.InfoContext(t.Context(), "hello")

	out := buf.String()
	if strings.Contains(out, "request_id") {
		t.Errorf("output unexpectedly contains request_id: %s", out)
	}

	if strings.Contains(out, "user_id") {
		t.Errorf("output unexpectedly contains user_id: %s", out)
	}
}
