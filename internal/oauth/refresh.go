package oauth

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

// RefreshTokenTTL is how long an issued refresh token is valid.
const RefreshTokenTTL = 30 * 24 * time.Hour

// RefreshTokenPrefix is the literal prefix on issued refresh tokens.
const RefreshTokenPrefix = "slm_rt_"

const refreshTokenRandomBytes = 32

// RefreshTokenInput holds the parameters needed to issue or rotate a refresh token.
type RefreshTokenInput struct {
	ClientID string
	Scope    string
	Resource string
	UserID   uuid.UUID
}

// RefreshToken is the persistent shape of an oauth_refresh_tokens row, minus the hash.
type RefreshToken struct {
	ExpiresAt time.Time
	ClientID  string
	Scope     string
	Resource  string
	ID        uuid.UUID
	UserID    uuid.UUID
}

// IssueRefreshToken inserts a new refresh token row and returns the plaintext.
func IssueRefreshToken(ctx context.Context, in RefreshTokenInput) (string, error) {
	plain, hash, err := generateRefreshToken()
	if err != nil {
		return "", fmt.Errorf("oauth.IssueRefreshToken: gen: %w", err)
	}

	id := uuid.Must(uuid.NewV7())

	_, err = database.Pool.Exec(ctx,
		`INSERT INTO oauth_refresh_tokens
		    (id, token_hash, client_id, user_id, scope, resource, expires_at)
		 VALUES (@id, @token_hash, @client_id, @user_id, @scope, @resource, @expires_at)`,
		pgx.NamedArgs{
			"id":         id,
			"token_hash": hash,
			"client_id":  in.ClientID,
			"user_id":    in.UserID,
			"scope":      in.Scope,
			"resource":   in.Resource,
			"expires_at": time.Now().Add(RefreshTokenTTL),
		},
	)
	if err != nil {
		return "", fmt.Errorf("oauth.IssueRefreshToken: insert: %w", err)
	}

	return plain, nil
}

// RotateRefreshToken atomically deletes the presented refresh token and
// issues a fresh one bound to the same (client, user, scope, resource).
// Returns ErrRefreshTokenNotFound if the presented token is missing or
// already rotated; ErrRefreshTokenExpired if past expiry.
func RotateRefreshToken(ctx context.Context, plain, clientID string) (RefreshToken, string, error) {
	hash := sha256.Sum256([]byte(plain))

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return RefreshToken{}, "", fmt.Errorf("oauth.RotateRefreshToken: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() //nolint:errcheck // rollback after commit is a no-op

	old, err := deleteRefreshTokenTx(ctx, tx, hash[:], clientID)
	if err != nil {
		return RefreshToken{}, "", err
	}

	if time.Now().After(old.ExpiresAt) {
		// commit anyway so the dead row stays deleted
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return RefreshToken{}, "", fmt.Errorf("oauth.RotateRefreshToken: commit (expired): %w", commitErr)
		}

		return RefreshToken{}, "", ErrRefreshTokenExpired
	}

	newPlain, newHash, err := generateRefreshToken()
	if err != nil {
		return RefreshToken{}, "", fmt.Errorf("oauth.RotateRefreshToken: gen new: %w", err)
	}

	newID := uuid.Must(uuid.NewV7())
	newExpires := time.Now().Add(RefreshTokenTTL)

	_, err = tx.Exec(ctx,
		`INSERT INTO oauth_refresh_tokens
		    (id, token_hash, client_id, user_id, scope, resource, expires_at)
		 VALUES (@id, @token_hash, @client_id, @user_id, @scope, @resource, @expires_at)`,
		pgx.NamedArgs{
			"id":         newID,
			"token_hash": newHash,
			"client_id":  old.ClientID,
			"user_id":    old.UserID,
			"scope":      old.Scope,
			"resource":   old.Resource,
			"expires_at": newExpires,
		},
	)
	if err != nil {
		return RefreshToken{}, "", fmt.Errorf("oauth.RotateRefreshToken: insert new: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return RefreshToken{}, "", fmt.Errorf("oauth.RotateRefreshToken: commit: %w", err)
	}

	return RefreshToken{
		ID:        newID,
		ClientID:  old.ClientID,
		UserID:    old.UserID,
		Scope:     old.Scope,
		Resource:  old.Resource,
		ExpiresAt: newExpires,
	}, newPlain, nil
}

// deleteRefreshTokenTx deletes the refresh-token row matching (hash, clientID)
// within tx and returns its persisted shape, or ErrRefreshTokenNotFound.
func deleteRefreshTokenTx(ctx context.Context, tx pgx.Tx, hash []byte, clientID string) (RefreshToken, error) {
	rows, err := tx.Query(ctx,
		`DELETE FROM oauth_refresh_tokens WHERE token_hash = @token_hash AND client_id = @client_id
		 RETURNING id, client_id, user_id, scope, resource, expires_at`,
		pgx.NamedArgs{"token_hash": hash, "client_id": clientID})
	if err != nil {
		return RefreshToken{}, fmt.Errorf("oauth.RotateRefreshToken: delete: %w", err)
	}

	rt, err := pgx.CollectOneRow(rows, func(r pgx.CollectableRow) (RefreshToken, error) {
		var rt RefreshToken
		if scanErr := r.Scan(
			&rt.ID, &rt.ClientID, &rt.UserID, &rt.Scope, &rt.Resource, &rt.ExpiresAt,
		); scanErr != nil {
			return RefreshToken{}, fmt.Errorf("scan refresh token: %w", scanErr)
		}

		return rt, nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RefreshToken{}, ErrRefreshTokenNotFound
		}

		return RefreshToken{}, fmt.Errorf("oauth.RotateRefreshToken: collect: %w", err)
	}

	return rt, nil
}

//nolint:gocritic // unnamedResult: (plaintext, hash, error) results are self-evident
func generateRefreshToken() (string, []byte, error) {
	buf := make([]byte, refreshTokenRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("rand: %w", err)
	}

	plain := RefreshTokenPrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf))
	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}
