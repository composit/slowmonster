package tickets

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Time represents time logged against a ticket.
type Time struct {
	StartedAt   *time.Time `db:"started_at" json:"started_at"`
	EndedAt     *time.Time `db:"ended_at" json:"ended_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	Description string     `db:"description" json:"description"`
	ID          uuid.UUID  `db:"id" json:"id"`
	UserID      uuid.UUID  `db:"user_id" json:"user_id"`
	TicketID    uuid.UUID  `db:"ticket_id" json:"ticket_id"`
}

// TimeQuery defines the parameters for listing times.
type TimeQuery struct {
	StartedAfter  *time.Time
	StartedBefore *time.Time
	TicketIDs     []uuid.UUID
	UserID        uuid.UUID
	OmitEnded     bool
}

// GetTimesByUserID returns all times in the database associated with a user id.
func GetTimesByUserID(ctx context.Context, userID uuid.UUID, query *TimeQuery) ([]Time, error) {
	queryStr := "SELECT times.id, times.user_id, ticket_id, tickets.description, started_at, ended_at, times.created_at, times.updated_at FROM times LEFT OUTER JOIN tickets ON times.ticket_id = tickets.id WHERE times.user_id = @user_id"

	args := pgx.NamedArgs{"user_id": userID}

	if len(query.TicketIDs) > 0 {
		queryStr += " AND ticket_id = ANY(@ticket_ids)"
		args["ticket_ids"] = query.TicketIDs
	}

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
func CreateTime(ctx context.Context, userID uuid.UUID, timeRecord *Time) (*Time, error) {
	timeRecord.UserID = userID
	timeRecord.ID = uuid.Must(uuid.NewV7())

	err := database.Pool.QueryRow(
		ctx,
		"INSERT INTO times (id, user_id, ticket_id, started_at, ended_at) VALUES (@id, @user_id, @ticket_id, @started_at, @ended_at) RETURNING created_at, updated_at",
		pgx.NamedArgs{
			"id":         timeRecord.ID,
			"user_id":    timeRecord.UserID,
			"ticket_id":  timeRecord.TicketID,
			"started_at": timeRecord.StartedAt,
			"ended_at":   timeRecord.EndedAt,
		},
	).Scan(&timeRecord.CreatedAt, &timeRecord.UpdatedAt)
	if err != nil {
		return &Time{}, fmt.Errorf("failed to insert new time record: %w", err)
	}

	return timeRecord, nil
}

// UpdateTime updates a time record in the database.
//
//nolint:dupl // UpdateTime and UpdateAmount share a pattern but operate on different types and queries
func UpdateTime(ctx context.Context, userID uuid.UUID, timeRecord *Time) (*Time, error) {
	// ensures users can only find and return values from their own times
	timeRecord.UserID = userID

	rows, err := database.Pool.Query(ctx,
		"SELECT times.id, times.user_id, ticket_id, tickets.description, started_at, ended_at, times.created_at, times.updated_at FROM times LEFT OUTER JOIN tickets ON times.ticket_id = tickets.id WHERE times.id = @id AND times.user_id = @user_id",
		pgx.NamedArgs{
			"id":      timeRecord.ID,
			"user_id": timeRecord.UserID,
		})
	if err != nil {
		return &Time{}, fmt.Errorf("failed to find time record to update: %w", err)
	}

	oldTime, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Time])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &Time{}, ErrNotFound
		}

		return &Time{}, fmt.Errorf("failed to find time record to update: %w", err)
	}

	// it would be more efficient to update the time in one query by building up the
	// sql query string, but this seems more straightforward, returning the full updated
	// time object
	newTime := mergeTime(&oldTime, timeRecord)

	// ensures users can only update their own times
	newTime.UserID = userID

	err = database.Pool.QueryRow(ctx,
		"UPDATE times SET started_at = @started_at, ended_at = @ended_at WHERE user_id = @user_id AND id = @id RETURNING updated_at",
		pgx.NamedArgs{
			"started_at": newTime.StartedAt,
			"ended_at":   newTime.EndedAt,
			"user_id":    newTime.UserID,
			"id":         newTime.ID,
		}).Scan(&newTime.UpdatedAt)
	if err != nil {
		return &Time{}, fmt.Errorf("failed to update time record: %w", err)
	}

	slog.DebugContext(ctx, "time updated", "id", newTime.ID)

	return newTime, nil
}

// DeleteTime deletes a time record from the database.
func DeleteTime(ctx context.Context, userID uuid.UUID, timeRecord *Time) (*Time, error) {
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

	if res.RowsAffected() == 0 {
		return timeRecord, ErrNotFound
	}

	slog.DebugContext(ctx, "time delete result", "result", res.String())

	return timeRecord, nil
}

func mergeTime(old, updated *Time) *Time {
	if updated.StartedAt != nil {
		old.StartedAt = updated.StartedAt
	}

	if updated.EndedAt != nil {
		old.EndedAt = updated.EndedAt
	}

	return old
}
