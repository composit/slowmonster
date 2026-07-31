// Package logging provides a custom slog handler that enriches log records
// with request-scoped values from the context.
package logging

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

// ContextHandler wraps an slog.Handler and automatically adds request-scoped
// attributes (request_id, user_id) from the context to every log record.
type ContextHandler struct {
	inner slog.Handler
}

// NewContextHandler returns a new ContextHandler wrapping the given handler.
func NewContextHandler(inner slog.Handler) *ContextHandler {
	return &ContextHandler{inner: inner}
}

// Enabled reports whether the inner handler handles records at the given level.
func (h *ContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle adds request-scoped attributes from the context and delegates to the inner handler.
func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error { //nolint:gocritic // signature required by slog.Handler interface
	if reqID, ok := ctx.Value(keys.RequestID{}).(string); ok {
		r.AddAttrs(slog.String("request_id", reqID))
	}

	if userID, ok := ctx.Value(keys.UserID{}).(uuid.UUID); ok {
		r.AddAttrs(slog.String("user_id", userID.String()))
	}

	if err := h.inner.Handle(ctx, r); err != nil {
		return fmt.Errorf("inner handler: %w", err)
	}

	return nil
}

// WithAttrs returns a new ContextHandler whose inner handler has the given attributes.
func (h *ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ContextHandler{inner: h.inner.WithAttrs(attrs)}
}

// WithGroup returns a new ContextHandler whose inner handler uses the given group name.
func (h *ContextHandler) WithGroup(name string) slog.Handler {
	return &ContextHandler{inner: h.inner.WithGroup(name)}
}
