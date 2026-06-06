// Package clitokens persists opaque CLI session tokens.
package clitokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Token is the persistent shape of a CLI session token row.
// Plaintext is never persisted — only the SHA-256 hash.
type Token struct {
	CreatedAt  time.Time  `db:"created_at"`
	LastUsedAt time.Time  `db:"last_used_at"`
	RevokedAt  *time.Time `db:"revoked_at"`
	Name       string     `db:"name"`
	TokenHash  []byte     `db:"token_hash"`
	ID         uuid.UUID  `db:"id"`
	UserID     uuid.UUID  `db:"user_id"`
}

// TokenPrefix is the literal prefix every CLI token plaintext starts with.
// Exposed so the auth interceptor can dispatch on it.
const TokenPrefix = "slm_"

const tokenRandomBytes = 32

// Generate returns a fresh token plaintext and its SHA-256 hash. The hash
// is what should be stored; the plaintext is returned to the CLI exactly
// once and never persisted.
func Generate() (string, []byte, error) { //nolint:gocritic // unnamedResult: (plaintext, hash, error) result types are self-evident
	tokenEncoding := base32.StdEncoding.WithPadding(base32.NoPadding)

	buf := make([]byte, tokenRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("clitokens: rand: %w", err)
	}

	body := strings.ToLower(tokenEncoding.EncodeToString(buf))
	plain := TokenPrefix + body

	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}

// HashPlaintext returns the SHA-256 hash for a plaintext token. Useful
// for the interceptor when it receives a plaintext over the wire.
func HashPlaintext(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))

	return sum[:]
}

// Insert persists a freshly generated token row. Caller provides the
// SHA-256 hash from Generate and the name the user chose.
func Insert(ctx context.Context, userID uuid.UUID, name string, hash []byte) (Token, error) {
	id := uuid.Must(uuid.NewV7())

	row := Token{
		ID:        id,
		UserID:    userID,
		TokenHash: hash,
		Name:      name,
	}

	err := database.Pool.QueryRow(
		ctx,
		`INSERT INTO cli_tokens (id, user_id, token_hash, name)
		 VALUES (@id, @user_id, @token_hash, @name)
		 RETURNING created_at, last_used_at`,
		pgx.NamedArgs{
			"id":         id,
			"user_id":    userID,
			"token_hash": hash,
			"name":       name,
		},
	).Scan(&row.CreatedAt, &row.LastUsedAt)
	if err != nil {
		return Token{}, fmt.Errorf("clitokens: insert: %w", err)
	}

	return row, nil
}

// LookupByHash returns the row matching the given hash. Returns
// ErrTokenNotFound on miss and ErrTokenRevoked if the row exists but has
// revoked_at set.
func LookupByHash(ctx context.Context, hash []byte) (Token, error) {
	if database.Pool == nil {
		return Token{}, ErrTokenNotFound
	}

	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, token_hash, name, created_at, last_used_at, revoked_at
		 FROM cli_tokens WHERE token_hash = @token_hash`,
		pgx.NamedArgs{"token_hash": hash})
	if err != nil {
		return Token{}, fmt.Errorf("clitokens: lookup: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Token])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Token{}, ErrTokenNotFound
		}

		return Token{}, fmt.Errorf("clitokens: collect: %w", err)
	}

	if row.RevokedAt != nil {
		return row, ErrTokenRevoked
	}

	return row, nil
}

// List returns all tokens for the user (revoked included) ordered by
// most-recently-used-first. Callers should filter or mark revoked rows
// at the presentation layer.
func List(ctx context.Context, userID uuid.UUID) ([]Token, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, token_hash, name, created_at, last_used_at, revoked_at
		 FROM cli_tokens WHERE user_id = @user_id
		 ORDER BY last_used_at DESC`,
		pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("clitokens: list: %w", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Token])
	if err != nil {
		return nil, fmt.Errorf("clitokens: collect: %w", err)
	}

	return out, nil
}

// RevokeByID sets revoked_at = now() on the row, scoped to the user.
// Returns ErrTokenNotFound if the row is missing or not owned.
func RevokeByID(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE cli_tokens SET revoked_at = now()
		 WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL`,
		pgx.NamedArgs{"id": id, "user_id": userID})
	if err != nil {
		return fmt.Errorf("clitokens: revoke by id: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// RevokeByName revokes the user's token with the given name. Returns
// ErrTokenNotFound if no unrevoked row matches; ErrAmbiguousName if
// more than one unrevoked row matches.
func RevokeByName(ctx context.Context, userID uuid.UUID, name string) error {
	rows, err := database.Pool.Query(ctx,
		`SELECT id FROM cli_tokens
		 WHERE user_id = @user_id AND name = @name AND revoked_at IS NULL`,
		pgx.NamedArgs{"user_id": userID, "name": name})
	if err != nil {
		return fmt.Errorf("clitokens: lookup by name: %w", err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("clitokens: collect names: %w", err)
	}

	switch len(ids) {
	case 0:
		return ErrTokenNotFound
	case 1:
		return RevokeByID(ctx, userID, ids[0])
	default:
		return ErrAmbiguousName
	}
}

// AdvanceLastUsed bumps last_used_at to now() for the row. Best-effort:
// the caller fires this in a goroutine and ignores the error.
func AdvanceLastUsed(ctx context.Context, id uuid.UUID) error {
	_, err := database.Pool.Exec(ctx,
		`UPDATE cli_tokens SET last_used_at = now() WHERE id = @id`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("clitokens: advance last_used: %w", err)
	}

	return nil
}
