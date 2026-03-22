package tickets

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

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
	StartedAfter  *time.Time
	StartedBefore *time.Time
	UserID        int64
	OmitEnded     bool
}

// GetTimesByUserID returns all times in the database associated with a user id.
func GetTimesByUserID(ctx context.Context, userID int64, query *TimeQuery) ([]Time, error) {
	queryStr := "SELECT times.id, times.user_id, ticket_id, tickets.description, started_at, broke_at, ended_at FROM times LEFT OUTER JOIN tickets ON times.ticket_id = tickets.id WHERE times.user_id = @user_id"

	args := pgx.NamedArgs{"user_id": userID}

	if query.StartedAfter != nil {
		queryStr += " AND started_at >= @started_after"
		args["started_after"] = query.StartedAfter
	}

	if query.StartedBefore != nil {
		queryStr += " AND started_at < @started_before"
		args["started_before"] = query.StartedBefore
	}

	if query.OmitEnded {
		queryStr += " AND ended_at IS NULL"
	}

	rows, err := database.Pool.Query(ctx, queryStr, args)
	if err != nil {
		return []Time{}, fmt.Errorf("error fetching times by user id: %w", err)
	}

	times, err := pgx.CollectRows(rows, pgx.RowToStructByName[Time])
	if err != nil {
		return []Time{}, fmt.Errorf("error collecting time rows: %w", err)
	}

	return times, nil
}

// CreateTime adds a new time record to the database.
func CreateTime(ctx context.Context, userID int64, timeRecord *Time) (*Time, error) {
	timeRecord.UserID = userID

	err := database.Pool.QueryRow(ctx,
		"INSERT INTO times (user_id, ticket_id, started_at, broke_at, ended_at) VALUES (@user_id, @ticket_id, @started_at, @broke_at, @ended_at) RETURNING id",
		pgx.NamedArgs{
			"user_id":    timeRecord.UserID,
			"ticket_id":  timeRecord.TicketID,
			"started_at": timeRecord.StartedAt,
			"broke_at":   timeRecord.BrokeAt,
			"ended_at":   timeRecord.EndedAt,
		},
	).Scan(&timeRecord.ID)
	if err != nil {
		return &Time{}, fmt.Errorf("failed to insert new time record: %w", err)
	}

	return timeRecord, nil
}

// UpdateTime updates a time record in the database.
func UpdateTime(ctx context.Context, userID int64, timeRecord *Time) (*Time, error) {
	// ensures users can only find and return values from their own times
	timeRecord.UserID = userID

	rows, err := database.Pool.Query(ctx,
		"SELECT times.id, times.user_id, ticket_id, tickets.description, started_at, broke_at, ended_at FROM times LEFT OUTER JOIN tickets ON times.ticket_id = tickets.id WHERE times.id = @id AND times.user_id = @user_id",
		pgx.NamedArgs{
			"id":      timeRecord.ID,
			"user_id": timeRecord.UserID,
		})
	if err != nil {
		return &Time{}, fmt.Errorf("failed to find time record to update: %w", err)
	}

	oldTime, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Time])
	if err != nil {
		return &Time{}, fmt.Errorf("failed to find time record to update: %w", err)
	}

	// it would be more efficient to update the time in one query by building up the
	// sql query string, but this seems more straightforward, returning the full updated
	// time object
	newTime := mergeTime(&oldTime, timeRecord)

	// ensures users can only update their own times
	newTime.UserID = userID

	res, err := database.Pool.Exec(ctx,
		"UPDATE times SET started_at = @started_at, broke_at = @broke_at, ended_at = @ended_at WHERE user_id = @user_id AND id = @id",
		pgx.NamedArgs{
			"started_at": newTime.StartedAt,
			"broke_at":   newTime.BrokeAt,
			"ended_at":   newTime.EndedAt,
			"user_id":    newTime.UserID,
			"id":         newTime.ID,
		})
	if err != nil {
		return &Time{}, fmt.Errorf("failed to update time record: %w", err)
	}

	slog.DebugContext(ctx, "time update result", "result", res.String())

	return newTime, nil
}

// DeleteTime deletes a time record from the database.
func DeleteTime(ctx context.Context, userID int64, timeRecord *Time) (*Time, error) {
	// ensures users can only find and return values from their own times
	timeRecord.UserID = userID

	res, err := database.Pool.Exec(ctx,
		"DELETE FROM times WHERE user_id = @user_id AND id = @id",
		pgx.NamedArgs{
			"user_id": timeRecord.UserID,
			"id":      timeRecord.ID,
		})
	if err != nil {
		return &Time{}, fmt.Errorf("failed to delete time record: %w", err)
	}

	slog.DebugContext(ctx, "time delete result", "result", res.String())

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
