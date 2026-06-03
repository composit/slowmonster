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

// Client is the persistent shape of an oauth_clients row.
type Client struct {
	ID                       uuid.UUID `db:"id"`
	ClientID                 string    `db:"client_id"`
	ClientSecretHash         []byte    `db:"client_secret_hash"`
	Name                     string    `db:"name"`
	RedirectURIs             []string  `db:"redirect_uris"`
	TokenEndpointAuthMethod  string    `db:"token_endpoint_auth_method"`
	GrantTypes               []string  `db:"grant_types"`
	Scope                    string    `db:"scope"`
	CreatedAt                time.Time `db:"created_at"`
}

const (
	// ClientIDPrefix is the literal prefix on registered client_id values.
	ClientIDPrefix = "slm_cli_"
	// ClientSecretPrefix is the literal prefix on issued client secrets.
	ClientSecretPrefix = "slm_cs_"

	clientIDRandomBytes     = 16
	clientSecretRandomBytes = 32
)

var clientEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Registration is the input to Register. RedirectURIs and Name are required;
// GrantTypes defaults to ["authorization_code", "refresh_token"] when empty;
// Scope defaults to "slowmo.read slowmo.write" when empty. AuthMethod must be
// one of "none", "client_secret_basic", "client_secret_post".
type Registration struct {
	Name                    string
	RedirectURIs            []string
	GrantTypes              []string
	Scope                   string
	TokenEndpointAuthMethod string
}

// Register inserts a new client and returns the persisted row plus the
// plaintext secret (only for confidential clients; empty for public).
func Register(ctx context.Context, in Registration) (Client, string, error) {
	if in.Name == "" {
		return Client{}, "", fmt.Errorf("oauth.Register: name required")
	}

	if len(in.RedirectURIs) == 0 {
		return Client{}, "", fmt.Errorf("oauth.Register: at least one redirect_uri required")
	}

	method := in.TokenEndpointAuthMethod
	if method == "" {
		method = "none"
	}

	if method != "none" && method != "client_secret_basic" && method != "client_secret_post" {
		return Client{}, "", fmt.Errorf("oauth.Register: unsupported token_endpoint_auth_method %q", method)
	}

	grantTypes := in.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{"authorization_code", "refresh_token"}
	}

	scope := in.Scope
	if scope == "" {
		scope = "slowmo.read slowmo.write"
	}

	clientID, err := generateClientID()
	if err != nil {
		return Client{}, "", fmt.Errorf("oauth.Register: gen client id: %w", err)
	}

	var (
		secretPlain string
		secretHash  []byte
	)

	if method != "none" {
		secretPlain, secretHash, err = generateClientSecret()
		if err != nil {
			return Client{}, "", fmt.Errorf("oauth.Register: gen client secret: %w", err)
		}
	}

	id := uuid.Must(uuid.NewV7())
	row := Client{
		ID:                      id,
		ClientID:                clientID,
		ClientSecretHash:        secretHash,
		Name:                    in.Name,
		RedirectURIs:            in.RedirectURIs,
		TokenEndpointAuthMethod: method,
		GrantTypes:              grantTypes,
		Scope:                   scope,
	}

	err = database.Pool.QueryRow(ctx,
		`INSERT INTO oauth_clients
		    (id, client_id, client_secret_hash, name, redirect_uris,
		     token_endpoint_auth_method, grant_types, scope)
		 VALUES (@id, @client_id, @client_secret_hash, @name, @redirect_uris,
		         @method, @grant_types, @scope)
		 RETURNING created_at`,
		pgx.NamedArgs{
			"id":                 id,
			"client_id":          clientID,
			"client_secret_hash": secretHash,
			"name":               in.Name,
			"redirect_uris":      in.RedirectURIs,
			"method":             method,
			"grant_types":        grantTypes,
			"scope":              scope,
		},
	).Scan(&row.CreatedAt)
	if err != nil {
		return Client{}, "", fmt.Errorf("oauth.Register: insert: %w", err)
	}

	return row, secretPlain, nil
}

// LookupByID returns the client with the given client_id.
func LookupByID(ctx context.Context, clientID string) (Client, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, client_id, client_secret_hash, name, redirect_uris,
		        token_endpoint_auth_method, grant_types, scope, created_at
		 FROM oauth_clients WHERE client_id = @client_id`,
		pgx.NamedArgs{"client_id": clientID})
	if err != nil {
		return Client{}, fmt.Errorf("oauth.LookupByID: query: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Client])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Client{}, ErrClientNotFound
		}

		return Client{}, fmt.Errorf("oauth.LookupByID: collect: %w", err)
	}

	return row, nil
}

// ValidateRedirectURI reports whether uri is in the client's registered set
// (exact string match per RFC 6749 §3.1.2).
func (c Client) ValidateRedirectURI(uri string) error {
	for _, r := range c.RedirectURIs {
		if r == uri {
			return nil
		}
	}

	return ErrRedirectURIMismatch
}

// VerifyClientSecret reports whether the supplied plaintext matches the
// stored hash. Returns false on public clients.
func (c Client) VerifyClientSecret(plain string) bool {
	if c.TokenEndpointAuthMethod == "none" || len(c.ClientSecretHash) == 0 {
		return false
	}

	sum := sha256.Sum256([]byte(plain))

	// constant-time compare
	if len(sum) != len(c.ClientSecretHash) {
		return false
	}

	var diff byte
	for i := range sum {
		diff |= sum[i] ^ c.ClientSecretHash[i]
	}

	return diff == 0
}

func generateClientID() (string, error) {
	buf := make([]byte, clientIDRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}

	return ClientIDPrefix + strings.ToLower(clientEncoding.EncodeToString(buf)), nil
}

func generateClientSecret() (string, []byte, error) {
	buf := make([]byte, clientSecretRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("rand: %w", err)
	}

	plain := ClientSecretPrefix + strings.ToLower(clientEncoding.EncodeToString(buf))
	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}
