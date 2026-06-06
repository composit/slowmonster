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

// AuthzCodeTTL is how long an issued authorization code is valid.
const AuthzCodeTTL = 10 * time.Minute

// AuthzCodePrefix is the literal prefix on issued authorization codes.
const AuthzCodePrefix = "slm_ac_"

const authzCodeRandomBytes = 32

// AuthzCodeInput holds the parameters needed to issue an authorization code.
type AuthzCodeInput struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Scope         string
	Resource      string
	UserID        uuid.UUID
}

// AuthzCode is the persistent shape of an oauth_authz_codes row.
type AuthzCode struct {
	ExpiresAt     time.Time
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Scope         string
	Resource      string
	ID            uuid.UUID
	UserID        uuid.UUID
}

// IssueAuthzCode generates a plaintext code, inserts the hash, and returns the plaintext.
func IssueAuthzCode(ctx context.Context, in AuthzCodeInput) (string, error) { //nolint:gocritic // in is part of the exported API; keep value parameter
	plain, hash, err := generateAuthzCode()
	if err != nil {
		return "", fmt.Errorf("oauth.IssueAuthzCode: gen: %w", err)
	}

	id := uuid.Must(uuid.NewV7())

	_, err = database.Pool.Exec(ctx,
		`INSERT INTO oauth_authz_codes
		    (id, code_hash, client_id, user_id, redirect_uri,
		     code_challenge, scope, resource, expires_at)
		 VALUES (@id, @code_hash, @client_id, @user_id, @redirect_uri,
		         @code_challenge, @scope, @resource, @expires_at)`,
		pgx.NamedArgs{
			"id":             id,
			"code_hash":      hash,
			"client_id":      in.ClientID,
			"user_id":        in.UserID,
			"redirect_uri":   in.RedirectURI,
			"code_challenge": in.CodeChallenge,
			"scope":          in.Scope,
			"resource":       in.Resource,
			"expires_at":     time.Now().Add(AuthzCodeTTL),
		},
	)
	if err != nil {
		return "", fmt.Errorf("oauth.IssueAuthzCode: insert: %w", err)
	}

	return plain, nil
}

// RedeemAuthzCode atomically looks up and deletes the code identified by `plain`,
// returning the persisted shape. Both missing and expired codes return ErrCodeNotFound;
// expired codes are not deleted, so they are not consumed without issuing a token.
// Concurrent redemption is safe: only one caller will get a row back.
func RedeemAuthzCode(ctx context.Context, plain string) (AuthzCode, error) {
	hash := sha256.Sum256([]byte(plain))

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return AuthzCode{}, fmt.Errorf("oauth.RedeemAuthzCode: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() //nolint:errcheck // rollback after commit is a no-op

	rows, err := tx.Query(ctx,
		`DELETE FROM oauth_authz_codes WHERE code_hash = @code_hash AND expires_at > now()
		 RETURNING id, client_id, user_id, redirect_uri,
		           code_challenge, scope, resource, expires_at`,
		pgx.NamedArgs{"code_hash": hash[:]})
	if err != nil {
		return AuthzCode{}, fmt.Errorf("oauth.RedeemAuthzCode: delete: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, func(r pgx.CollectableRow) (AuthzCode, error) {
		var ac AuthzCode
		if scanErr := r.Scan(
			&ac.ID, &ac.ClientID, &ac.UserID, &ac.RedirectURI,
			&ac.CodeChallenge, &ac.Scope, &ac.Resource, &ac.ExpiresAt,
		); scanErr != nil {
			return AuthzCode{}, fmt.Errorf("scan authz code: %w", scanErr)
		}

		return ac, nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthzCode{}, ErrCodeNotFound
		}

		return AuthzCode{}, fmt.Errorf("oauth.RedeemAuthzCode: collect: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return AuthzCode{}, fmt.Errorf("oauth.RedeemAuthzCode: commit: %w", err)
	}

	return row, nil
}

//nolint:gocritic // unnamedResult: (plaintext, hash, error) results are self-evident
func generateAuthzCode() (string, []byte, error) {
	buf := make([]byte, authzCodeRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("rand: %w", err)
	}

	plain := AuthzCodePrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf))
	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}
