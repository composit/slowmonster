package tickets_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// TestCountOpenChildren_EmptyInput verifies the empty-input short-circuit:
// CountOpenChildren returns an empty map and never touches the database when
// given no parent IDs. This needs no DB, so it runs in the default test suite.
func TestCountOpenChildren_EmptyInput(t *testing.T) {
	t.Parallel()

	counts, err := tickets.CountOpenChildren(context.Background(), uuid.New(), nil)
	if err != nil {
		t.Fatalf("CountOpenChildren(nil): %v", err)
	}

	if len(counts) != 0 {
		t.Errorf("empty input should yield empty map, got %d entries", len(counts))
	}
}
