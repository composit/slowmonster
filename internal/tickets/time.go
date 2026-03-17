package tickets

import (
	"log/slog"
	"strings"
	"time"

	"github.com/pkg/errors"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Time represents time logged against a ticket.
type Time struct {
	StartedAt   *time.Time `db:"started_at" json:"started_at"`
	BrokeAt     *time.Time `db:"broke_at" json:"broke_at"`
	EndedAt     *time.Time `db:"ended_at" json:"ended_at"`
	Description string     `db:"description" json:"description"`
	ID          int64      `db:"id" json:"id"`
	UserID      int64      `db:"user_id" json:"user_id"`
	TicketID    int64      `db:"ticket_id" json:"ticket_id"`
}

// TimeQuery defines the parameters for listing times.
type TimeQuery struct {
	StartedAfter  *time.Time `db:"started_after"`
	StartedBefore *time.Time `db:"started_before"`
	UserID        int64      `db:"user_id"`
	OmitEnded     bool
}

// GetTimesByUserID returns all times in the database associated with a user id.
func GetTimesByUserID(userID int64, query *TimeQuery) ([]Time, error) {
	query.UserID = userID

	queryParts := []string{"SELECT times.id, times.user_id, ticket_id, description, started_at, broke_at, ended_at FROM times LEFT OUTER JOIN tickets ON times.ticket_id = tickets.id where times.user_id = :user_id"}

	if query.StartedAfter != nil {
		queryParts = append(queryParts, "started_at >= :started_after")
	}

	if query.StartedBefore != nil {
		queryParts = append(queryParts, "started_at < :started_before")
	}

	if query.OmitEnded {
		queryParts = append(queryParts, "ended_at IS NULL")
	}

	queryStr := strings.Join(queryParts, " AND ")

	stmt, err := database.DB.PrepareNamed(queryStr)
	if err != nil {
		return []Time{}, errors.Wrap(err, "failed to create the time lister named statement")
	}

	times := []Time{}

	if selectErr := stmt.Select(&times, query); selectErr != nil {
		return []Time{}, errors.Wrap(selectErr, "error fetching times by user id")
	}

	return times, nil
}

// CreateTime adds a new time record to the database.
func CreateTime(userID int64, timeRecord *Time) (*Time, error) {
	timeRecord.UserID = userID

	if err := timeInserter.Get(&timeRecord.ID, timeRecord); err != nil {
		return &Time{}, errors.Wrap(err, "failed to insert new time record")
	}

	return timeRecord, nil
}

// UpdateTime updates a time record in the database.
func UpdateTime(userID int64, timeRecord *Time) (*Time, error) {
	// ensures users can only find and return values from their own times
	timeRecord.UserID = userID

	var oldTime Time
	if err := timeFinder.Get(&oldTime, timeRecord); err != nil {
		return &Time{}, errors.Wrap(err, "failed to find time record to update")
	}

	// it would be more efficient to update the time in one query by building up the
	// sql query string, but this seems more straightforward, returning the full updated
	// time object
	newTime := mergeTime(&oldTime, timeRecord)

	// ensures users can only update their own times
	newTime.UserID = userID

	res, err := timeUpdater.Exec(newTime)
	if err != nil {
		return &Time{}, errors.Wrap(err, "failed to update time record")
	}

	slog.Debug("time update result", "result", res)

	return newTime, nil
}

// DeleteTime deletes a time record from the database.
func DeleteTime(userID int64, timeRecord *Time) (*Time, error) {
	// ensures users can only find and return values from their own times
	timeRecord.UserID = userID

	res, err := timeDeleter.Exec(timeRecord)
	if err != nil {
		return &Time{}, errors.Wrap(err, "failed to delete time record")
	}

	slog.Debug("time delete result", "result", res)

	return timeRecord, nil
}

func mergeTime(old, updated *Time) *Time {
	if updated.StartedAt != nil {
		old.StartedAt = updated.StartedAt
	}

	if updated.BrokeAt != nil {
		old.BrokeAt = updated.BrokeAt
	}

	if updated.EndedAt != nil {
		old.EndedAt = updated.EndedAt
	}

	return old
}
