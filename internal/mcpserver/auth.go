package mcpserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
)

var (
	errInvalidClaims    = errors.New("invalid claims")
	errIssuerMismatch   = errors.New("issuer mismatch")
	errAudienceMismatch = errors.New("audience mismatch")
	errKidNotInJWKS     = errors.New("kid not in JWKS")
	errJWKSNilResponse  = errors.New("jwks fetch: nil response")
	errJWKSStatus       = errors.New("jwks fetch: unexpected status")
)

// mapString returns the string value at key in m, or "" if absent or not a string.
func mapString(m map[string]any, key string) string {
	s, ok := m[key].(string)
	if !ok {
		return ""
	}

	return s
}

// ValidatorConfig holds the static settings for token validation.
type ValidatorConfig struct {
	HTTPClient       *http.Client
	ExpectedIssuer   string
	ExpectedAudience string
	JWKSURL          string
	JWKSRefresh      time.Duration
}

// Validator validates incoming bearer tokens.
type Validator struct {
	fetchedAt time.Time
	keys      map[string]*ecdsa.PublicKey
	cfg       ValidatorConfig
	mu        sync.RWMutex
}

// NewValidator returns a Validator. JWKSRefresh defaults to 1 hour.
func NewValidator(cfg ValidatorConfig) *Validator {
	if cfg.JWKSRefresh <= 0 {
		cfg.JWKSRefresh = time.Hour
	}

	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}

	return &Validator{cfg: cfg, keys: make(map[string]*ecdsa.PublicKey)}
}

// Claims is the validated subset of the JWT.
type Claims struct {
	Scope  string
	UserID uuid.UUID
}

// HasScope reports whether the token carries the given scope.
func (c Claims) HasScope(s string) bool {
	return slices.Contains(strings.Fields(c.Scope), s)
}

// Validate verifies signature + iss/aud/exp and returns the parsed Claims.
func (v *Validator) Validate(ctx context.Context, tokenStr string) (Claims, error) {
	tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		return v.keyForKid(ctx, mapString(t.Header, "kid"))
	})
	if err != nil {
		return Claims{}, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || !tok.Valid {
		return Claims{}, errInvalidClaims
	}

	if iss := mapString(claims, "iss"); iss != v.cfg.ExpectedIssuer {
		return Claims{}, fmt.Errorf("%w: %q", errIssuerMismatch, iss)
	}

	if aud := mapString(claims, "aud"); aud != v.cfg.ExpectedAudience {
		return Claims{}, fmt.Errorf("%w: %q", errAudienceMismatch, aud)
	}

	uid, err := uuid.Parse(mapString(claims, "user_id"))
	if err != nil {
		return Claims{}, fmt.Errorf("user_id parse: %w", err)
	}

	return Claims{UserID: uid, Scope: mapString(claims, "scope")}, nil
}

func (v *Validator) keyForKid(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	v.mu.RLock()

	if time.Since(v.fetchedAt) < v.cfg.JWKSRefresh {
		if k, ok := v.keys[kid]; ok {
			v.mu.RUnlock()

			return k, nil
		}
	}

	v.mu.RUnlock()

	if err := v.refreshJWKS(ctx); err != nil {
		return nil, err
	}

	v.mu.RLock()
	defer v.mu.RUnlock()

	if k, ok := v.keys[kid]; ok {
		return k, nil
	}
	// If kid is empty, return any single key (legacy compatibility).
	if kid == "" && len(v.keys) == 1 {
		for _, k := range v.keys {
			return k, nil
		}
	}

	return nil, fmt.Errorf("%w: kid %q", errKidNotInJWKS, kid)
}

type jwkRaw struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwksRaw struct {
	Keys []jwkRaw `json:"keys"`
}

func (v *Validator) refreshJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.cfg.JWKSURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("jwks request: %w", err)
	}

	resp, err := v.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("jwks fetch: %w", err)
	}

	if resp == nil {
		return errJWKSNilResponse
	}

	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.WarnContext(ctx, "jwks: close response body", "error", cerr)
		}
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("jwks read: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d: %s", errJWKSStatus, resp.StatusCode, body)
	}

	var raw jwksRaw
	if err = json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("jwks decode: %w", err)
	}

	next, err := decodeJWKSKeys(raw)
	if err != nil {
		return err
	}

	v.mu.Lock()
	v.keys = next
	v.fetchedAt = time.Now()
	v.mu.Unlock()

	return nil
}

// decodeJWKSKeys parses the EC P-521 keys from a JWKS document, keyed by kid.
func decodeJWKSKeys(raw jwksRaw) (map[string]*ecdsa.PublicKey, error) {
	next := make(map[string]*ecdsa.PublicKey, len(raw.Keys))

	for _, k := range raw.Keys {
		if k.Kty != "EC" || k.Crv != "P-521" {
			continue
		}

		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, fmt.Errorf("jwks x decode: %w", err)
		}

		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, fmt.Errorf("jwks y decode: %w", err)
		}

		next[k.Kid] = &ecdsa.PublicKey{
			Curve: elliptic.P521(),
			X:     new(big.Int).SetBytes(xb),
			Y:     new(big.Int).SetBytes(yb),
		}
	}

	return next, nil
}
