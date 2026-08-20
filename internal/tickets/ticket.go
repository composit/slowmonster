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

// ErrCycleDetected is returned when setting a parent would create a cycle in the ticket hierarchy.
var ErrCycleDetected = errors.New("setting this parent would create a cycle")

// ErrUnclosedDescendants is returned when an update would close a ticket
// that still has un-closed descendants.
var ErrUnclosedDescendants = errors.New("ticket has un-closed descendants")

// ErrCannotCloseRecurring is returned when an update would close a ticket
// that still has its recurrence fields set. The user must clear
// recurrence_count / recurrence_unit before the ticket can be closed.
var ErrCannotCloseRecurring = errors.New(
	"cannot close a recurring ticket; remove the recurrence fields (recurrence_count, recurrence_unit) before closing",
)

// ErrNotFound is returned when a record could not be found, typically
// because it does not exist or is not owned by the authenticated user.
var ErrNotFound = errors.New("not found")

const ticketColumns = `id, user_id, description, notes, closed_at, completed_at, priority, "order", parent_id, start_time, recurrence_count, recurrence_unit, start_time_anchor, created_at, updated_at`

// Ticket is an activity that a user can log time or amounts against.
type Ticket struct {
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at" json:"updated_at"`
	ParentID        *uuid.UUID `db:"parent_id" json:"parent_id"`
	Priority        *int64     `db:"priority" json:"priority"`
	StartTimeAnchor *time.Time `db:"start_time_anchor" json:"start_time_anchor"`
	StartTime       *time.Time `db:"start_time" json:"start_time"`
	CompletedAt     *time.Time `db:"completed_at" json:"completed_at"`
	ClosedAt        *time.Time `db:"closed_at" json:"closed_at"`
	Order           *float64   `db:"order" json:"order"`
	RecurrenceUnit  *string    `db:"recurrence_unit" json:"recurrence_unit"`
	RecurrenceCount *int64     `db:"recurrence_count" json:"recurrence_count"`
	Description     string     `db:"description" json:"description"`
	Notes           string     `db:"notes" json:"notes"`
	UserID          uuid.UUID  `db:"user_id" json:"user_id"`
	ID              uuid.UUID  `db:"id" json:"id"`
}

// GetTicketsByUserID returns all tickets in the database associated with a user id.
func GetTicketsByUserID(ctx context.Context, id uuid.UUID) ([]Ticket, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE user_id = @user_id`,
		pgx.NamedArgs{"user_id": id})
	if err != nil {
		return []Ticket{}, fmt.Errorf("error fetching tickets by user id: %w", err)
	}

	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return []Ticket{}, fmt.Errorf("error collecting ticket rows: %w", err)
	}

	return tickets, nil
}

// TicketQuery defines the optional filters for listing tickets.
type TicketQuery struct {
	ClosedAfter  *time.Time
	ClosedBefore *time.Time
}

// GetClosedTicketsByUserID returns the user's closed tickets whose closed_at
// falls within [ClosedAfter, ClosedBefore), newest first. A nil bound leaves
// that side of the range open.
func GetClosedTicketsByUserID(ctx context.Context, userID uuid.UUID, query *TicketQuery) ([]Ticket, error) {
	queryStr := `SELECT ` + ticketColumns + ` FROM tickets WHERE user_id = @user_id AND closed_at IS NOT NULL`
	args := pgx.NamedArgs{"user_id": userID}

	if query.ClosedAfter != nil {
		queryStr += " AND closed_at >= @closed_after"
		args["closed_after"] = query.ClosedAfter
	}

	if query.ClosedBefore != nil {
		queryStr += " AND closed_at < @closed_before"
		args["closed_before"] = query.ClosedBefore
	}

	queryStr += " ORDER BY closed_at DESC"

	rows, err := database.Pool.Query(ctx, queryStr, args)
	if err != nil {
		return []Ticket{}, fmt.Errorf("error fetching closed tickets by user id: %w", err)
	}

	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return []Ticket{}, fmt.Errorf("error collecting ticket rows: %w", err)
	}

	return tickets, nil
}

// GetTicketByID returns a single ticket by its ID, scoped to the given user.
func GetTicketByID(ctx context.Context, userID, ticketID uuid.UUID) (*Ticket, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = @id AND user_id = @user_id`,
		pgx.NamedArgs{"id": ticketID, "user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("error fetching ticket by id: %w", err)
	}

	ticket, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return nil, fmt.Errorf("error collecting ticket row: %w", err)
	}

	return &ticket, nil
}

// GetTicketsByParent returns tickets for a user filtered by parent.
// If parentID is nil, returns root tickets (where parent_id IS NULL).
func GetTicketsByParent(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID) ([]Ticket, error) {
	query := `SELECT ` + ticketColumns + ` FROM tickets WHERE user_id = @user_id`
	args := pgx.NamedArgs{"user_id": userID}

	if parentID == nil {
		query += " AND parent_id IS NULL"
	} else {
		query += " AND parent_id = @parent_id"
		args["parent_id"] = *parentID
	}

	query += ` ORDER BY id`

	rows, err := database.Pool.Query(ctx, query, args)
	if err != nil {
		return []Ticket{}, fmt.Errorf("error fetching tickets by parent: %w", err)
	}

	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return []Ticket{}, fmt.Errorf("error collecting ticket rows: %w", err)
	}

	return tickets, nil
}

// CountOpenChildren returns, for each parent ID, the number of direct children
// that are not closed (closed_at IS NULL), scoped to userID. This mirrors the
// web frontend's filterOpen rule so the count matches what the ticket list
// displays. Parents with zero open children are absent from the returned map.
// An empty parentIDs slice returns an empty map without querying.
func CountOpenChildren(ctx context.Context, userID uuid.UUID, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	counts := make(map[uuid.UUID]int, len(parentIDs))
	if len(parentIDs) == 0 {
		return counts, nil
	}

	rows, err := database.Pool.Query(ctx,
		`SELECT parent_id, COUNT(*) AS n
		FROM tickets
		WHERE user_id = @user_id
			AND parent_id = ANY(@parent_ids)
			AND closed_at IS NULL
		GROUP BY parent_id`,
		pgx.NamedArgs{"user_id": userID, "parent_ids": parentIDs})
	if err != nil {
		return nil, fmt.Errorf("error counting open children: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			parentID uuid.UUID
			n        int
		)

		if errScan := rows.Scan(&parentID, &n); errScan != nil {
			return nil, fmt.Errorf("error scanning child count row: %w", errScan)
		}

		counts[parentID] = n
	}

	if errRows := rows.Err(); errRows != nil {
		return nil, fmt.Errorf("error iterating child count rows: %w", errRows)
	}

	return counts, nil
}

// GetAncestors returns the chain of ancestors for a ticket, from immediate parent to root.
func GetAncestors(ctx context.Context, userID, ticketID uuid.UUID) ([]Ticket, error) {
	rows, err := database.Pool.Query(ctx,
		`WITH RECURSIVE ancestors AS (
			SELECT `+ticketColumns+`
			FROM tickets WHERE id = (SELECT parent_id FROM tickets WHERE id = @ticket_id AND user_id = @user_id)
			UNION ALL
			SELECT t.id, t.user_id, t.description, t.notes, t.closed_at, t.completed_at, t.priority, t."order", t.parent_id, t.start_time, t.recurrence_count, t.recurrence_unit, t.start_time_anchor, t.created_at, t.updated_at
			FROM tickets t JOIN ancestors a ON t.id = a.parent_id
		)
		SELECT `+ticketColumns+` FROM ancestors`,
		pgx.NamedArgs{"ticket_id": ticketID, "user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("error fetching ancestors: %w", err)
	}

	ancestors, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return nil, fmt.Errorf("error collecting ancestor rows: %w", err)
	}

	// Reverse so root is first
	for i, j := 0, len(ancestors)-1; i < j; i, j = i+1, j-1 {
		ancestors[i], ancestors[j] = ancestors[j], ancestors[i]
	}

	return ancestors, nil
}

// GetAncestorsForMany returns the ancestor chain for each leaf ticket ID,
// scoped to userID. Each value slice is ordered immediate-parent-first →
// root-last (matching GetAncestors). Tickets with no parent get a nil slice
// (treated identically to empty by len() and range). Empty input returns an empty map.
//
// Implementation: one recursive CTE walks parent_id upward from each leaf,
// tagging rows with the originating leaf so the caller can demultiplex.
func GetAncestorsForMany(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID) (map[uuid.UUID][]Ticket, error) { //nolint:funlen // long SQL query body
	out := make(map[uuid.UUID][]Ticket, len(ticketIDs))

	if len(ticketIDs) == 0 {
		return out, nil
	}

	for _, id := range ticketIDs {
		out[id] = nil
	}

	rows, err := database.Pool.Query(ctx,
		`WITH RECURSIVE walk AS (
			SELECT t.id AS leaf_id,
			       p.id, p.user_id, p.description, p.notes, p.closed_at, p.completed_at,
			       p.priority, p."order", p.parent_id, p.start_time,
			       p.recurrence_count, p.recurrence_unit, p.start_time_anchor,
			       p.created_at, p.updated_at,
			       1 AS depth
			FROM tickets t
			JOIN tickets p ON p.id = t.parent_id AND p.user_id = @user_id
			WHERE t.id = ANY(@ids) AND t.user_id = @user_id
			UNION ALL
			SELECT w.leaf_id,
			       p.id, p.user_id, p.description, p.notes, p.closed_at, p.completed_at,
			       p.priority, p."order", p.parent_id, p.start_time,
			       p.recurrence_count, p.recurrence_unit, p.start_time_anchor,
			       p.created_at, p.updated_at,
			       w.depth + 1
			FROM walk w
			JOIN tickets p ON p.id = w.parent_id AND p.user_id = @user_id
		)
		SELECT leaf_id, id, user_id, description, notes, closed_at, completed_at,
		       priority, "order", parent_id, start_time,
		       recurrence_count, recurrence_unit, start_time_anchor,
		       created_at, updated_at, depth
		FROM walk
		ORDER BY leaf_id, depth ASC`,
		pgx.NamedArgs{"user_id": userID, "ids": ticketIDs})
	if err != nil {
		return nil, fmt.Errorf("fetching ancestors for many: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			leafID uuid.UUID
			t      Ticket
			depth  int
		)

		if err := rows.Scan(
			&leafID,
			&t.ID, &t.UserID, &t.Description, &t.Notes, &t.ClosedAt, &t.CompletedAt,
			&t.Priority, &t.Order, &t.ParentID, &t.StartTime,
			&t.RecurrenceCount, &t.RecurrenceUnit, &t.StartTimeAnchor,
			&t.CreatedAt, &t.UpdatedAt,
			&depth,
		); err != nil {
			return nil, fmt.Errorf("scanning ancestor row: %w", err)
		}

		out[leafID] = append(out[leafID], t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating ancestor rows: %w", err)
	}

	return out, nil
}

// CreateTicket adds a ticket record to the database.
func CreateTicket(ctx context.Context, userID uuid.UUID, ticket *Ticket) (*Ticket, error) {
	ticket.UserID = userID
	ticket.ID = uuid.Must(uuid.NewV7())

	// On create, treat "old" as an empty ticket — recurrence going from
	// nil to set is an "add", which snapshots anchors from the current
	// start_time.
	applyAnchorLifecycle(&Ticket{}, ticket)

	if err := validateTicket(ticket); err != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", err)
	}

	err := database.Pool.QueryRow(
		ctx,
		`INSERT INTO tickets (id, user_id, description, notes, closed_at, completed_at, priority, "order", parent_id, start_time, recurrence_count, recurrence_unit, start_time_anchor) VALUES (@id, @user_id, @description, @notes, @closed_at, @completed_at, @priority, @order, @parent_id, @start_time, @recurrence_count, @recurrence_unit, @start_time_anchor) RETURNING created_at, updated_at`,
		pgx.NamedArgs{
			"id":                ticket.ID,
			"user_id":           ticket.UserID,
			"description":       ticket.Description,
			"notes":             ticket.Notes,
			"closed_at":         ticket.ClosedAt,
			"completed_at":      ticket.CompletedAt,
			"priority":          ticket.Priority,
			"order":             ticket.Order,
			"parent_id":         ticket.ParentID,
			"start_time":        ticket.StartTime,
			"recurrence_count":  ticket.RecurrenceCount,
			"recurrence_unit":   ticket.RecurrenceUnit,
			"start_time_anchor": ticket.StartTimeAnchor,
		},
	).Scan(&ticket.CreatedAt, &ticket.UpdatedAt)
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to insert new ticket record: %w", err)
	}

	return ticket, nil
}

// UpdateTicket updates a ticket record in the database.
func UpdateTicket(ctx context.Context, userID uuid.UUID, ticket *Ticket) (*Ticket, error) { //nolint:cyclop // sequential guard checks; splitting would obscure the flow
	ticket.UserID = userID

	rows, err := database.Pool.Query(ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = @id AND user_id = @user_id`,
		pgx.NamedArgs{
			"id":      ticket.ID,
			"user_id": ticket.UserID,
		})
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to find ticket record to update: %w", err)
	}

	oldTicket, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to find ticket record to update: %w", err)
	}

	// Snapshot the DB state before mergeTicket mutates oldTicket; both the
	// anchor lifecycle and the recurrence trigger need the original values.
	originalOld := oldTicket

	newTicket := mergeTicket(&oldTicket, ticket)
	newTicket.UserID = userID

	if cycleErr := checkNoCycle(ctx, newTicket); cycleErr != nil {
		return &Ticket{}, cycleErr
	}

	applyAnchorLifecycle(&originalOld, newTicket)

	if originalOld.CompletedAt == nil && newTicket.CompletedAt != nil && newTicket.RecurrenceCount != nil {
		applyRecurrence(newTicket, time.Now())
	}

	if recErr := checkNotRecurringOnClose(&originalOld, newTicket); recErr != nil {
		return &Ticket{}, recErr
	}

	if closeErr := checkClosable(ctx, userID, &originalOld, newTicket); closeErr != nil {
		return &Ticket{}, closeErr
	}

	if validErr := validateTicket(newTicket); validErr != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", validErr)
	}

	if persistErr := persistTicketUpdate(ctx, newTicket); persistErr != nil {
		return &Ticket{}, persistErr
	}

	slog.DebugContext(ctx, "ticket updated", "id", newTicket.ID)

	return newTicket, nil
}

// persistTicketUpdate writes the merged ticket fields to the database and
// refreshes the ticket's updated_at timestamp in place.
func persistTicketUpdate(ctx context.Context, t *Ticket) error {
	err := database.Pool.QueryRow(ctx,
		`UPDATE tickets SET description = @description, notes = @notes, closed_at = @closed_at, completed_at = @completed_at, priority = @priority, "order" = @order, parent_id = @parent_id, start_time = @start_time, recurrence_count = @recurrence_count, recurrence_unit = @recurrence_unit, start_time_anchor = @start_time_anchor WHERE user_id = @user_id AND id = @id RETURNING updated_at`,
		pgx.NamedArgs{
			"description":       t.Description,
			"notes":             t.Notes,
			"closed_at":         t.ClosedAt,
			"completed_at":      t.CompletedAt,
			"priority":          t.Priority,
			"order":             t.Order,
			"parent_id":         t.ParentID,
			"start_time":        t.StartTime,
			"recurrence_count":  t.RecurrenceCount,
			"recurrence_unit":   t.RecurrenceUnit,
			"start_time_anchor": t.StartTimeAnchor,
			"user_id":           t.UserID,
			"id":                t.ID,
		}).Scan(&t.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update ticket record: %w", err)
	}

	return nil
}

// checkNoCycle returns ErrCycleDetected if setting the ticket's parent would
// create a cycle in the ticket hierarchy.
func checkNoCycle(ctx context.Context, t *Ticket) error {
	if t.ParentID == nil {
		return nil
	}

	isCycle, err := isAncestor(ctx, t.ID, *t.ParentID)
	if err != nil {
		return fmt.Errorf("checking for cycles: %w", err)
	}

	if isCycle {
		return ErrCycleDetected
	}

	return nil
}

// checkClosable returns ErrUnclosedDescendants if the update closes a ticket
// that still has unclosed descendants. It is a no-op unless the update
// transitions the ticket from open to closed.
func checkClosable(ctx context.Context, userID uuid.UUID, old, updated *Ticket) error {
	if old.ClosedAt != nil || updated.ClosedAt == nil {
		return nil
	}

	hasOpen, err := hasUnclosedDescendant(ctx, userID, updated.ID)
	if err != nil {
		return fmt.Errorf("checking descendants on close: %w", err)
	}

	if hasOpen {
		return ErrUnclosedDescendants
	}

	return nil
}

// checkNotRecurringOnClose returns ErrCannotCloseRecurring if the update
// closes a ticket that still carries recurrence fields. It is a no-op
// unless the update transitions the ticket from open to closed.
// RecurrenceCount is the canonical recurrence marker here (matching the
// completion trigger in UpdateTicket); the invariant that count and unit
// must both be set is enforced later by validateTicket.
func checkNotRecurringOnClose(old, updated *Ticket) error {
	if old.ClosedAt != nil || updated.ClosedAt == nil {
		return nil
	}

	if updated.RecurrenceCount != nil {
		return ErrCannotCloseRecurring
	}

	return nil
}

func mergeTicket(old, updated *Ticket) *Ticket {
	old.Description = updated.Description
	old.Notes = updated.Notes
	old.Priority = updated.Priority
	old.Order = updated.Order
	old.ParentID = updated.ParentID
	old.ClosedAt = updated.ClosedAt
	old.CompletedAt = updated.CompletedAt
	old.StartTime = updated.StartTime
	old.RecurrenceCount = updated.RecurrenceCount
	old.RecurrenceUnit = updated.RecurrenceUnit
	// Anchors are server-owned and not merged from user input.
	// They are managed by applyAnchorLifecycle (Task 8).

	return old
}

// isAncestor checks whether ticketID appears in the ancestor chain starting from startID.
// Returns true if setting startID as a parent of ticketID would create a cycle.
func isAncestor(ctx context.Context, ticketID, startID uuid.UUID) (bool, error) {
	var exists bool

	err := database.Pool.QueryRow(
		ctx,
		`WITH RECURSIVE ancestors AS (
			SELECT id, parent_id FROM tickets WHERE id = @start_id
			UNION ALL
			SELECT t.id, t.parent_id FROM tickets t JOIN ancestors a ON t.id = a.parent_id
		)
		SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = @ticket_id)`,
		pgx.NamedArgs{
			"start_id":  startID,
			"ticket_id": ticketID,
		},
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking ancestor chain: %w", err)
	}

	return exists, nil
}

// hasUnclosedDescendant reports whether ticketID has any descendant
// (at any depth) whose closed_at is NULL. Scoped to userID to match
// the rest of the package's user isolation; cross-user parent_id rows
// (which should not exist) cannot participate in the walk.
func hasUnclosedDescendant(ctx context.Context, userID, ticketID uuid.UUID) (bool, error) {
	var exists bool

	err := database.Pool.QueryRow(
		ctx,
		`WITH RECURSIVE descendants AS (
			SELECT id, closed_at FROM tickets
			WHERE parent_id = @ticket_id AND user_id = @user_id
			UNION ALL
			SELECT t.id, t.closed_at FROM tickets t
			JOIN descendants d ON t.parent_id = d.id
			WHERE t.user_id = @user_id
		)
		SELECT EXISTS (SELECT 1 FROM descendants WHERE closed_at IS NULL)`,
		pgx.NamedArgs{
			"ticket_id": ticketID,
			"user_id":   userID,
		},
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking descendants: %w", err)
	}

	return exists, nil
}
