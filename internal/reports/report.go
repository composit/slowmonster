package reports

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// uniqueViolationCode is the PostgreSQL SQLSTATE for a unique constraint violation.
const uniqueViolationCode = "23505"

// ErrNotFound is returned when a report cannot be found for the given user/name.
var ErrNotFound = errors.New("report not found")

// ErrTicketNotOwned is returned when an entry references a ticket that does
// not belong to the calling user (or does not exist).
var ErrTicketNotOwned = errors.New("ticket not owned by user")

// ErrDuplicateName is returned when Create is called with a name that already
// exists for the user.
var ErrDuplicateName = errors.New("report with this name already exists")

// ErrNoEntries is returned when Create is called with no entries.
var ErrNoEntries = errors.New("report must have at least one entry")

// Report is a named collection of entries owned by one user.
type Report struct {
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
	Name      string    `db:"name"`
	Entries   []Entry   `db:"-"`
	ID        uuid.UUID `db:"id"`
	UserID    uuid.UUID `db:"user_id"`
}

// Entry is one row in a report: ticket × metric × style × period_weeks × goal.
// Time-metric goals are seconds (seconds per day for "average" style).
type Entry struct {
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
	Metric      string    `db:"metric"`
	Style       string    `db:"style"`
	ID          uuid.UUID `db:"id"`
	ReportID    uuid.UUID `db:"report_id"`
	TicketID    uuid.UUID `db:"ticket_id"`
	Order       float64   `db:"order"`
	Goal        float64   `db:"goal"`
	PeriodWeeks int32     `db:"period_weeks"`
}

// Create inserts a report and its entries inside a single transaction.
// The caller must have validated name, metric, style, period before calling.
// Ticket ownership is enforced here: any entry referencing a ticket not owned
// by userID returns ErrTicketNotOwned.
func Create(ctx context.Context, userID uuid.UUID, name string, entries []Entry) (*Report, error) {
	if len(entries) == 0 {
		return nil, ErrNoEntries
	}

	if err := checkTicketOwnership(ctx, userID, entries); err != nil {
		return nil, err
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			slog.WarnContext(ctx, "reports: rollback failed", "error", rbErr)
		}
	}()

	reportID := uuid.Must(uuid.NewV7())

	r, err := insertReportRow(ctx, tx, reportID, userID, name)
	if err != nil {
		return nil, err
	}

	r.Entries, err = insertEntries(ctx, tx, reportID, entries)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return &r, nil
}

// insertReportRow inserts the reports row, translating a unique-name conflict
// into ErrDuplicateName.
func insertReportRow(ctx context.Context, tx pgx.Tx, reportID, userID uuid.UUID, name string) (Report, error) {
	row := tx.QueryRow(ctx,
		`INSERT INTO reports (id, user_id, name) VALUES (@id, @user_id, @name)
		RETURNING id, user_id, name, created_at, updated_at`,
		pgx.NamedArgs{"id": reportID, "user_id": userID, "name": name})

	var r Report
	if err := row.Scan(&r.ID, &r.UserID, &r.Name, &r.CreatedAt, &r.UpdatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
			return Report{}, fmt.Errorf("%w: %q", ErrDuplicateName, name)
		}

		return Report{}, fmt.Errorf("inserting report: %w", err)
	}

	return r, nil
}

// insertEntries inserts each report entry within the given transaction,
// returning the inserted rows in order.
func insertEntries(ctx context.Context, tx pgx.Tx, reportID uuid.UUID, entries []Entry) ([]Entry, error) {
	out := make([]Entry, 0, len(entries))

	for i := range entries {
		e := &entries[i]
		entryID := uuid.Must(uuid.NewV7())

		entryRow := tx.QueryRow(ctx,
			`INSERT INTO report_entries (id, report_id, ticket_id, "order", metric, style, period_weeks, goal)
			VALUES (@id, @report_id, @ticket_id, @order, @metric, @style, @period_weeks, @goal)
			RETURNING id, report_id, ticket_id, "order", metric, style, period_weeks, goal, created_at, updated_at`,
			pgx.NamedArgs{
				"id":           entryID,
				"report_id":    reportID,
				"ticket_id":    e.TicketID,
				"order":        float64(i),
				"metric":       e.Metric,
				"style":        e.Style,
				"period_weeks": e.PeriodWeeks,
				"goal":         e.Goal,
			})

		var inserted Entry
		if err := entryRow.Scan(&inserted.ID, &inserted.ReportID, &inserted.TicketID, &inserted.Order,
			&inserted.Metric, &inserted.Style, &inserted.PeriodWeeks, &inserted.Goal,
			&inserted.CreatedAt, &inserted.UpdatedAt); err != nil {
			return nil, fmt.Errorf("inserting entry %d: %w", i, err)
		}

		out = append(out, inserted)
	}

	return out, nil
}

// List returns all reports for a user, alphabetically by name, with entries
// loaded and sorted by order.
func List(ctx context.Context, userID uuid.UUID) ([]Report, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, name, created_at, updated_at
		FROM reports WHERE user_id = @user_id ORDER BY name`,
		pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("listing reports: %w", err)
	}

	reports, err := pgx.CollectRows(rows, pgx.RowToStructByName[Report])
	if err != nil {
		return nil, fmt.Errorf("collecting reports: %w", err)
	}

	for i := range reports {
		entries, err := entriesForReport(ctx, reports[i].ID)
		if err != nil {
			return nil, err
		}

		reports[i].Entries = entries
	}

	return reports, nil
}

// GetByName returns one report by name for the given user, with entries
// loaded and sorted by order. Returns ErrNotFound if no row matches.
func GetByName(ctx context.Context, userID uuid.UUID, name string) (*Report, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, name, created_at, updated_at
		FROM reports WHERE user_id = @user_id AND name = @name`,
		pgx.NamedArgs{"user_id": userID, "name": name})
	if err != nil {
		return nil, fmt.Errorf("fetching report by name: %w", err)
	}

	r, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Report])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", ErrNotFound, name)
		}

		return nil, fmt.Errorf("collecting report row: %w", err)
	}

	entries, err := entriesForReport(ctx, r.ID)
	if err != nil {
		return nil, err
	}

	r.Entries = entries

	return &r, nil
}

func entriesForReport(ctx context.Context, reportID uuid.UUID) ([]Entry, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, report_id, ticket_id, "order", metric, style, period_weeks, goal, created_at, updated_at
		FROM report_entries WHERE report_id = @report_id ORDER BY "order"`,
		pgx.NamedArgs{"report_id": reportID})
	if err != nil {
		return nil, fmt.Errorf("listing entries: %w", err)
	}

	entries, err := pgx.CollectRows(rows, pgx.RowToStructByName[Entry])
	if err != nil {
		return nil, fmt.Errorf("collecting entries: %w", err)
	}

	return entries, nil
}

func checkTicketOwnership(ctx context.Context, userID uuid.UUID, entries []Entry) error {
	seen := make(map[uuid.UUID]bool, len(entries))

	for i := range entries {
		ticketID := entries[i].TicketID
		if seen[ticketID] {
			continue
		}

		seen[ticketID] = true

		if _, err := tickets.GetTicketByID(ctx, userID, ticketID); err != nil {
			return fmt.Errorf("%w: %s", ErrTicketNotOwned, ticketID)
		}
	}

	return nil
}

// Delete removes a report by name for the given user. Cascade drops entries.
// Returns ErrNotFound if no row matched.
func Delete(ctx context.Context, userID uuid.UUID, name string) error {
	cmd, err := database.Pool.Exec(ctx,
		`DELETE FROM reports WHERE user_id = @user_id AND name = @name`,
		pgx.NamedArgs{"user_id": userID, "name": name})
	if err != nil {
		return fmt.Errorf("deleting report: %w", err)
	}

	if cmd.RowsAffected() == 0 {
		return fmt.Errorf("%w: %q", ErrNotFound, name)
	}

	return nil
}

// Rename changes a report's name for the given user. Validates the new name,
// maps a unique-name conflict to ErrDuplicateName, and returns the renamed
// report with its entries loaded. Returns ErrNotFound if no report matched.
func Rename(ctx context.Context, userID uuid.UUID, oldName, newName string) (*Report, error) {
	if err := ValidateName(newName); err != nil {
		return nil, err
	}

	row := database.Pool.QueryRow(ctx,
		`UPDATE reports SET name = @new_name
		WHERE user_id = @user_id AND name = @old_name
		RETURNING id, user_id, name, created_at, updated_at`,
		pgx.NamedArgs{"user_id": userID, "old_name": oldName, "new_name": newName})

	var r Report
	if err := row.Scan(&r.ID, &r.UserID, &r.Name, &r.CreatedAt, &r.UpdatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateName, newName)
		}

		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", ErrNotFound, oldName)
		}

		return nil, fmt.Errorf("renaming report: %w", err)
	}

	entries, err := entriesForReport(ctx, r.ID)
	if err != nil {
		return nil, err
	}

	r.Entries = entries

	return &r, nil
}

// AddEntry appends a new entry to an existing report owned by userID. The
// caller must have validated e.Metric, e.Style, e.PeriodWeeks. Ticket
// ownership is enforced here. The new entry is ordered after all existing
// entries. e.ID and e.Order on input are ignored; the server assigns them.
// Returns ErrNotFound if the report does not exist, ErrTicketNotOwned if the
// ticket is not owned by userID.
func AddEntry(ctx context.Context, userID uuid.UUID, reportName string, e *Entry) (*Entry, error) {
	if err := checkTicketOwnership(ctx, userID, []Entry{*e}); err != nil {
		return nil, err
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			slog.WarnContext(ctx, "reports: rollback failed", "error", rbErr)
		}
	}()

	var reportID uuid.UUID
	if err = tx.QueryRow(ctx,
		`SELECT id FROM reports WHERE user_id = @user_id AND name = @name`,
		pgx.NamedArgs{"user_id": userID, "name": reportName}).Scan(&reportID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", ErrNotFound, reportName)
		}

		return nil, fmt.Errorf("looking up report: %w", err)
	}

	var nextOrder float64
	if err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX("order"), -1) + 1 FROM report_entries WHERE report_id = @report_id`,
		pgx.NamedArgs{"report_id": reportID}).Scan(&nextOrder); err != nil {
		return nil, fmt.Errorf("computing next order: %w", err)
	}

	entryID := uuid.Must(uuid.NewV7())

	row := tx.QueryRow(ctx,
		`INSERT INTO report_entries (id, report_id, ticket_id, "order", metric, style, period_weeks, goal)
		VALUES (@id, @report_id, @ticket_id, @order, @metric, @style, @period_weeks, @goal)
		RETURNING id, report_id, ticket_id, "order", metric, style, period_weeks, goal, created_at, updated_at`,
		pgx.NamedArgs{
			"id": entryID, "report_id": reportID, "ticket_id": e.TicketID, "order": nextOrder,
			"metric": e.Metric, "style": e.Style, "period_weeks": e.PeriodWeeks, "goal": e.Goal,
		})

	var inserted Entry
	if err = row.Scan(&inserted.ID, &inserted.ReportID, &inserted.TicketID, &inserted.Order,
		&inserted.Metric, &inserted.Style, &inserted.PeriodWeeks, &inserted.Goal,
		&inserted.CreatedAt, &inserted.UpdatedAt); err != nil {
		return nil, fmt.Errorf("inserting entry: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return &inserted, nil
}

// EntryPatch is a partial update to a report entry. Nil fields are left
// unchanged. TicketID, if set, must reference a ticket owned by the user.
type EntryPatch struct {
	TicketID    *uuid.UUID
	Metric      *string
	Style       *string
	PeriodWeeks *int32
	Goal        *float64
}

// validatePatch validates any changed metric/style/period_weeks and re-checks
// ticket ownership only when TicketID changes. Nil fields are skipped.
func validatePatch(ctx context.Context, userID uuid.UUID, p EntryPatch) error {
	if p.Metric != nil {
		if err := ValidateMetric(*p.Metric); err != nil {
			return err
		}
	}

	if p.Style != nil {
		if err := ValidateStyle(*p.Style); err != nil {
			return err
		}
	}

	if p.PeriodWeeks != nil {
		if err := ValidatePeriodWeeks(*p.PeriodWeeks); err != nil {
			return err
		}
	}

	if p.TicketID != nil {
		if err := checkTicketOwnership(ctx, userID, []Entry{{TicketID: *p.TicketID}}); err != nil {
			return err
		}
	}

	return nil
}

// UpdateEntry applies a partial update to a single report entry, scoped to
// userID via the entry's parent report. Validates any changed metric/style/
// period_weeks and re-checks ticket ownership only when TicketID changes.
// Returns ErrNotFound if the entry is not owned by userID.
func UpdateEntry(ctx context.Context, userID, entryID uuid.UUID, p EntryPatch) (*Entry, error) {
	if err := validatePatch(ctx, userID, p); err != nil {
		return nil, err
	}

	row := database.Pool.QueryRow(ctx,
		`UPDATE report_entries e SET
			ticket_id    = COALESCE(@ticket_id, e.ticket_id),
			metric       = COALESCE(@metric, e.metric),
			style        = COALESCE(@style, e.style),
			period_weeks = COALESCE(@period_weeks, e.period_weeks),
			goal         = COALESCE(@goal, e.goal)
		FROM reports r
		WHERE e.id = @id AND e.report_id = r.id AND r.user_id = @user_id
		RETURNING e.id, e.report_id, e.ticket_id, e."order", e.metric, e.style, e.period_weeks, e.goal, e.created_at, e.updated_at`,
		pgx.NamedArgs{
			"id": entryID, "user_id": userID,
			"ticket_id": p.TicketID, "metric": p.Metric, "style": p.Style,
			"period_weeks": p.PeriodWeeks, "goal": p.Goal,
		})

	var updated Entry
	if err := row.Scan(&updated.ID, &updated.ReportID, &updated.TicketID, &updated.Order,
		&updated.Metric, &updated.Style, &updated.PeriodWeeks, &updated.Goal,
		&updated.CreatedAt, &updated.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: entry %s", ErrNotFound, entryID)
		}

		return nil, fmt.Errorf("updating entry: %w", err)
	}

	return &updated, nil
}

// DeleteEntry removes a single report entry scoped to userID via its parent
// report. Deleting the last entry of a report is permitted. Returns
// ErrNotFound if the entry is not owned by userID.
func DeleteEntry(ctx context.Context, userID, entryID uuid.UUID) error {
	cmd, err := database.Pool.Exec(ctx,
		`DELETE FROM report_entries e
		USING reports r
		WHERE e.id = @id AND e.report_id = r.id AND r.user_id = @user_id`,
		pgx.NamedArgs{"id": entryID, "user_id": userID})
	if err != nil {
		return fmt.Errorf("deleting entry: %w", err)
	}

	if cmd.RowsAffected() == 0 {
		return fmt.Errorf("%w: entry %s", ErrNotFound, entryID)
	}

	return nil
}
