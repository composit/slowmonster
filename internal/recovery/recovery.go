// Package recovery provides single-use account recovery codes.
package recovery

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

const (
	// codeAlphabet excludes 0/O, 1/I/L for unambiguous reading.
	codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ"
	codeLength   = 12 // raw alphabet chars; displayed with two dashes (length 14).
	batchSize    = 10
)

// GenerateBatch returns batchSize fresh recovery codes in display
// format (XXXX-XXXX-XXXX).
func GenerateBatch() ([]string, error) {
	out := make([]string, 0, batchSize)
	seen := make(map[string]struct{}, batchSize)

	for len(out) < batchSize {
		c, err := generateCode()
		if err != nil {
			return nil, err
		}

		if _, dup := seen[c]; dup {
			continue
		}

		seen[c] = struct{}{}
		out = append(out, c)
	}

	return out, nil
}

// generateCode returns one code in display format (XXXX-XXXX-XXXX).
func generateCode() (string, error) {
	raw := make([]byte, codeLength)

	for i := range raw {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			return "", fmt.Errorf("recovery: rand: %w", err)
		}

		raw[i] = codeAlphabet[n.Int64()]
	}

	return fmt.Sprintf("%s-%s-%s", raw[0:4], raw[4:8], raw[8:12]), nil
}

// normalizeCode returns the canonical form for hashing/comparison:
// uppercased, all whitespace and dashes stripped.
func normalizeCode(s string) string {
	s = strings.ToUpper(s)

	var b strings.Builder

	b.Grow(len(s))

	for _, r := range s {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' {
			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}

const bcryptCost = 12

// Persist generates a fresh batch, persists hashed copies, deletes any
// prior codes for the user, and returns the plaintext codes (caller
// must show them once and discard).
func Persist(ctx context.Context, userID uuid.UUID) ([]string, error) {
	codes, err := GenerateBatch()
	if err != nil {
		return nil, err
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("recovery: begin tx: %w", err)
	}

	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			slog.WarnContext(ctx, "recovery: rollback failed", "error", rbErr)
		}
	}()

	if _, err := tx.Exec(
		ctx,
		"DELETE FROM recovery_codes WHERE user_id = @user_id",
		pgx.NamedArgs{"user_id": userID},
	); err != nil {
		return nil, fmt.Errorf("recovery: clear prior codes: %w", err)
	}

	for _, c := range codes {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(normalizeCode(c)), bcryptCost)
		if hashErr != nil {
			return nil, fmt.Errorf("recovery: hash: %w", hashErr)
		}

		if _, err := tx.Exec(
			ctx,
			"INSERT INTO recovery_codes (id, user_id, code_hash) VALUES (@id, @user_id, @code_hash)",
			pgx.NamedArgs{
				"id":        uuid.Must(uuid.NewV7()),
				"user_id":   userID,
				"code_hash": hash,
			},
		); err != nil {
			return nil, fmt.Errorf("recovery: insert: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("recovery: commit: %w", err)
	}

	return codes, nil
}

// CountUnused returns how many unredeemed codes the user has.
func CountUnused(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int

	if err := database.Pool.QueryRow(
		ctx,
		"SELECT count(*) FROM recovery_codes WHERE user_id = @user_id AND used_at IS NULL",
		pgx.NamedArgs{"user_id": userID},
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("recovery: count: %w", err)
	}

	return n, nil
}

// Redeem checks the supplied code (in any case/with any dashes) against
// the user's unused recovery codes. On match, marks it used and returns
// nil. On no match returns ErrCodeNotFound. Caller is responsible for
// rate limiting.
func Redeem(ctx context.Context, userID uuid.UUID, supplied string) error {
	canonical := normalizeCode(supplied)
	if canonical == "" {
		return ErrCodeNotFound
	}

	rows, err := database.Pool.Query(
		ctx,
		"SELECT id, code_hash FROM recovery_codes WHERE user_id = @user_id AND used_at IS NULL",
		pgx.NamedArgs{"user_id": userID},
	)
	if err != nil {
		return fmt.Errorf("recovery: query unused: %w", err)
	}

	type row struct {
		Hash []byte    `db:"code_hash"`
		ID   uuid.UUID `db:"id"`
	}

	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return fmt.Errorf("recovery: collect rows: %w", err)
	}

	for _, c := range candidates {
		if cmpErr := bcrypt.CompareHashAndPassword(c.Hash, []byte(canonical)); cmpErr == nil {
			if _, err := database.Pool.Exec(
				ctx,
				"UPDATE recovery_codes SET used_at = @ts WHERE id = @id",
				pgx.NamedArgs{"id": c.ID, "ts": time.Now().UTC()},
			); err != nil {
				return fmt.Errorf("recovery: mark used: %w", err)
			}

			return nil
		}
	}

	return ErrCodeNotFound
}
