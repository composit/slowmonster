// Package credentials persists WebAuthn credentials.
package credentials

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

var (
	// ErrNotFound is returned when a credential lookup matches no row.
	ErrNotFound = errors.New("credential not found")
	// ErrNotOwned is returned when a credential exists but belongs to a
	// different user than the caller asserted.
	ErrNotOwned = errors.New("credential not owned by user")
)

// aaguidLen is the byte length of a WebAuthn AAGUID (a raw UUID).
const aaguidLen = 16

// Credential is the persistent shape of a passkey.
type Credential struct {
	CreatedAt      time.Time  `db:"created_at"`
	LastUsedAt     *time.Time `db:"last_used_at"`
	ClonedAt       *time.Time `db:"cloned_at"`
	AAGUID         *uuid.UUID `db:"aaguid"`
	Name           string     `db:"name"`
	Transports     []string   `db:"transports"`
	PublicKey      []byte     `db:"public_key"`
	CredentialID   []byte     `db:"credential_id"`
	SignCount      int64      `db:"sign_count"`
	ID             uuid.UUID  `db:"id"`
	UserID         uuid.UUID  `db:"user_id"`
	BackupEligible bool       `db:"backup_eligible"`
	BackupState    bool       `db:"backup_state"`
}

// List returns the user's credentials in creation order.
func List(ctx context.Context, userID uuid.UUID) ([]Credential, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, credential_id, public_key, aaguid, sign_count,
		        transports, name, backup_eligible, backup_state,
		        cloned_at, created_at, last_used_at
		 FROM webauthn_credentials WHERE user_id = @user_id
		 ORDER BY created_at`,
		pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("credentials: list: %w", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Credential])
	if err != nil {
		return nil, fmt.Errorf("credentials: collect: %w", err)
	}

	return out, nil
}

// Insert persists a fresh credential as part of registration finish.
func Insert(ctx context.Context, userID uuid.UUID, name string, c *webauthn.Credential) (Credential, error) {
	id := uuid.Must(uuid.NewV7())

	var aaguid *uuid.UUID

	if len(c.Authenticator.AAGUID) == aaguidLen {
		parsed, parseErr := uuid.FromBytes(c.Authenticator.AAGUID)
		if parseErr == nil && parsed != uuid.Nil {
			aaguid = &parsed
		}
	}

	transports := make([]string, 0, len(c.Transport))
	for _, t := range c.Transport {
		transports = append(transports, string(t))
	}

	row := Credential{
		ID:             id,
		UserID:         userID,
		CredentialID:   c.ID,
		PublicKey:      c.PublicKey,
		AAGUID:         aaguid,
		SignCount:      int64(c.Authenticator.SignCount),
		Transports:     transports,
		Name:           name,
		BackupEligible: c.Flags.BackupEligible,
		BackupState:    c.Flags.BackupState,
	}

	if err := database.Pool.QueryRow(
		ctx,
		`INSERT INTO webauthn_credentials
		   (id, user_id, credential_id, public_key, aaguid, sign_count, transports, name,
		    backup_eligible, backup_state)
		 VALUES (@id, @user_id, @credential_id, @public_key, @aaguid, @sign_count, @transports, @name,
		         @backup_eligible, @backup_state)
		 RETURNING created_at`,
		pgx.NamedArgs{
			"id":              id,
			"user_id":         userID,
			"credential_id":   c.ID,
			"public_key":      c.PublicKey,
			"aaguid":          aaguid,
			"sign_count":      int64(c.Authenticator.SignCount),
			"transports":      transports,
			"name":            name,
			"backup_eligible": c.Flags.BackupEligible,
			"backup_state":    c.Flags.BackupState,
		},
	).Scan(&row.CreatedAt); err != nil {
		return Credential{}, fmt.Errorf("credentials: insert: %w", err)
	}

	return row, nil
}

// DeleteByID removes a credential, scoped to the asserting user.
// Returns ErrNotOwned if the row exists but belongs to someone else;
// returns nil with no rows affected if the row is already gone.
func DeleteByID(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		"DELETE FROM webauthn_credentials WHERE id = @id AND user_id = @user_id",
		pgx.NamedArgs{"id": id, "user_id": userID})
	if err != nil {
		return fmt.Errorf("credentials: delete: %w", err)
	}

	if tag.RowsAffected() == 0 {
		// Distinguish "not yours" vs "already gone" by checking existence.
		var exists bool

		if err := database.Pool.QueryRow(
			ctx,
			"SELECT EXISTS(SELECT 1 FROM webauthn_credentials WHERE id = @id)",
			pgx.NamedArgs{"id": id},
		).Scan(&exists); err != nil {
			return fmt.Errorf("credentials: existence check: %w", err)
		}

		if exists {
			return ErrNotOwned
		}
	}

	return nil
}

// LookupByCredentialID finds a credential by its raw WebAuthn credential
// ID (as returned in an assertion). Returns ErrNotFound if no row
// matches.
func LookupByCredentialID(ctx context.Context, credentialID []byte) (Credential, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, credential_id, public_key, aaguid, sign_count,
		        transports, name, backup_eligible, backup_state,
		        cloned_at, created_at, last_used_at
		 FROM webauthn_credentials WHERE credential_id = @credential_id`,
		pgx.NamedArgs{"credential_id": credentialID})
	if err != nil {
		return Credential{}, fmt.Errorf("credentials: lookup by credential_id: %w", err)
	}

	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Credential])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Credential{}, ErrNotFound
		}

		return Credential{}, fmt.Errorf("credentials: collect: %w", err)
	}

	return out, nil
}

// AdvanceSignCount sets sign_count to newCount and last_used_at to
// now() for the given credential row. Returns ErrNotFound if no row was
// updated.
func AdvanceSignCount(ctx context.Context, id uuid.UUID, newCount int64) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE webauthn_credentials
		 SET sign_count = @sign_count, last_used_at = now()
		 WHERE id = @id`,
		pgx.NamedArgs{"id": id, "sign_count": newCount})
	if err != nil {
		return fmt.Errorf("credentials: advance sign_count: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// MarkCloned sets cloned_at = now() on the given credential row.
// Returns ErrNotFound if no row was updated. Idempotent — calling it on
// an already-cloned row overwrites cloned_at with the current time,
// which is fine.
func MarkCloned(ctx context.Context, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE webauthn_credentials SET cloned_at = now() WHERE id = @id`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("credentials: mark cloned: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
