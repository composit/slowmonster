package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// Client is the persistent shape of an oauth_clients row.
type Client struct {
	CreatedAt               time.Time `db:"created_at"`
	ClientID                string    `db:"client_id"`
	Name                    string    `db:"name"`
	TokenEndpointAuthMethod string    `db:"token_endpoint_auth_method"`
	Scope                   string    `db:"scope"`
	ClientSecretHash        []byte    `db:"client_secret_hash"`
	RedirectURIs            []string  `db:"redirect_uris"`
	GrantTypes              []string  `db:"grant_types"`
	ID                      uuid.UUID `db:"id"`
}

const (
	// ClientIDPrefix is the literal prefix on registered client_id values.
	ClientIDPrefix = "slm_cli_"
	// ClientSecretPrefix is the literal prefix on issued client secrets.
	ClientSecretPrefix = "slm_cs_"

	clientIDRandomBytes     = 16
	clientSecretRandomBytes = 32

	// authMethodNone is the token_endpoint_auth_method for public clients.
	authMethodNone = "none"
)

var (
	errNameRequired          = errors.New("oauth.Register: name required")
	errRedirectURIRequired   = errors.New("oauth.Register: at least one redirect_uri required")
	errUnsupportedAuthMethod = errors.New("oauth.Register: unsupported token_endpoint_auth_method")
)

// Registration is the input to Register. RedirectURIs and Name are required;
// GrantTypes defaults to ["authorization_code", "refresh_token"] when empty;
// Scope defaults to "slowmo.read slowmo.write" when empty. AuthMethod must be
// one of "none", "client_secret_basic", "client_secret_post".
type Registration struct {
	Name                    string
	Scope                   string
	TokenEndpointAuthMethod string
	RedirectURIs            []string
	GrantTypes              []string
}

// normalizedRegistration holds the validated, defaulted registration inputs.
type normalizedRegistration struct {
	method     string
	scope      string
	grantTypes []string
}

// normalizeRegistration validates a Registration and fills in the method,
// grant types, and scope defaults.
func normalizeRegistration(in *Registration) (normalizedRegistration, error) {
	if in.Name == "" {
		return normalizedRegistration{}, errNameRequired
	}

	if len(in.RedirectURIs) == 0 {
		return normalizedRegistration{}, errRedirectURIRequired
	}

	method := in.TokenEndpointAuthMethod
	if method == "" {
		method = authMethodNone
	}

	if method != authMethodNone && method != "client_secret_basic" && method != "client_secret_post" {
		return normalizedRegistration{}, fmt.Errorf("%w %q", errUnsupportedAuthMethod, method)
	}

	grantTypes := in.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{"authorization_code", "refresh_token"}
	}

	scope := in.Scope
	if scope == "" {
		scope = "slowmo.read slowmo.write"
	}

	return normalizedRegistration{method: method, grantTypes: grantTypes, scope: scope}, nil
}

// Register inserts a new client and returns the persisted row plus the
// plaintext secret (only for confidential clients; empty for public).
func Register(ctx context.Context, in Registration) (Client, string, error) { //nolint:gocritic // in is part of the exported API; keep value parameter
	norm, err := normalizeRegistration(&in)
	if err != nil {
		return Client{}, "", err
	}

	clientID, err := generateClientID()
	if err != nil {
		return Client{}, "", fmt.Errorf("oauth.Register: gen client id: %w", err)
	}

	var (
		secretPlain string
		secretHash  []byte
	)

	if norm.method != authMethodNone {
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
		TokenEndpointAuthMethod: norm.method,
		GrantTypes:              norm.grantTypes,
		Scope:                   norm.scope,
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
			"method":             norm.method,
			"grant_types":        norm.grantTypes,
			"scope":              norm.scope,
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
func (c Client) ValidateRedirectURI(uri string) error { //nolint:gocritic // value receiver is part of the exported API
	if slices.Contains(c.RedirectURIs, uri) {
		return nil
	}

	return ErrRedirectURIMismatch
}

// VerifyClientSecret reports whether the supplied plaintext matches the
// stored hash. Returns false on public clients.
func (c Client) VerifyClientSecret(plain string) bool { //nolint:gocritic // value receiver is part of the exported API
	if c.TokenEndpointAuthMethod == authMethodNone || len(c.ClientSecretHash) == 0 {
		return false
	}

	sum := sha256.Sum256([]byte(plain))

	return subtle.ConstantTimeCompare(sum[:], c.ClientSecretHash) == 1
}

func generateClientID() (string, error) {
	buf := make([]byte, clientIDRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}

	enc := base32.StdEncoding.WithPadding(base32.NoPadding)

	return ClientIDPrefix + strings.ToLower(enc.EncodeToString(buf)), nil
}

//nolint:gocritic // unnamedResult: (plaintext, hash, error) results are self-evident
func generateClientSecret() (string, []byte, error) {
	buf := make([]byte, clientSecretRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("rand: %w", err)
	}

	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	plain := ClientSecretPrefix + strings.ToLower(enc.EncodeToString(buf))
	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}
