package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RunOneAt is RunOne with an injected clock, so integration tests can place
// entries deterministically around the user's local midnight.
func RunOneAt(ctx context.Context, userID uuid.UUID, def *Report, now time.Time) (Executed, error) {
	loc, err := userLocation(ctx, userID)
	if err != nil {
		return Executed{}, err
	}

	return runOne(ctx, userID, def, now, loc)
}
