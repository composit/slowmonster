package oauth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Grant is the persistent shape of an oauth_grants row.
type Grant struct {
	ClientID string
	Scope    string
	UserID   uuid.UUID
}

// RememberGrant upserts a remembered-consent row for (userID, clientID). On
// conflict the stored scope is replaced with the new scope; this is "latest
// wins", not a union. Callers should pass the full set of scopes the user
// just consented to so that ScopeContains lookups work correctly afterward.
func RememberGrant(ctx context.Context, userID uuid.UUID, clientID, scope string) error {
	_, err := database.Pool.Exec(ctx,
		`INSERT INTO oauth_grants (user_id, client_id, scope)
		 VALUES (@user_id, @client_id, @scope)
		 ON CONFLICT (user_id, client_id) DO UPDATE
		 SET scope = excluded.scope,
		     granted_at = now()`,
		pgx.NamedArgs{
			"user_id":   userID,
			"client_id": clientID,
			"scope":     scope,
		},
	)
	if err != nil {
		return fmt.Errorf("oauth.RememberGrant: upsert: %w", err)
	}

	return nil
}

// LookupGrant returns the remembered grant for (userID, clientID) or ErrGrantNotFound.
func LookupGrant(ctx context.Context, userID uuid.UUID, clientID string) (Grant, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT user_id, client_id, scope FROM oauth_grants
		 WHERE user_id = @user_id AND client_id = @client_id`,
		pgx.NamedArgs{"user_id": userID, "client_id": clientID})
	if err != nil {
		return Grant{}, fmt.Errorf("oauth.LookupGrant: query: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, func(r pgx.CollectableRow) (Grant, error) {
		var g Grant
		if scanErr := r.Scan(&g.UserID, &g.ClientID, &g.Scope); scanErr != nil {
			return Grant{}, fmt.Errorf("scan grant: %w", scanErr)
		}

		return g, nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Grant{}, ErrGrantNotFound
		}

		return Grant{}, fmt.Errorf("oauth.LookupGrant: collect: %w", err)
	}

	return row, nil
}

// ScopeContains reports whether every token in requested appears in granted.
// Both arguments are space-separated scope strings. An empty requested scope
// is always contained; an empty granted scope only contains the empty request.
func ScopeContains(granted, requested string) bool {
	req := scopeTokens(requested)
	if len(req) == 0 {
		return true
	}

	grantedTokens := scopeTokens(granted)
	gset := make(map[string]struct{}, len(grantedTokens))

	for _, g := range grantedTokens {
		gset[g] = struct{}{}
	}

	for _, r := range req {
		if _, ok := gset[r]; !ok {
			return false
		}
	}

	return true
}

func scopeTokens(s string) []string {
	if s == "" {
		return nil
	}

	return strings.Fields(s)
}
