package mcpserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
)

// ValidatorConfig holds the static settings for token validation.
type ValidatorConfig struct {
	ExpectedIssuer   string
	ExpectedAudience string
	JWKSURL          string
	// JWKSRefresh controls how long a cached JWKS is reused before re-fetch.
	JWKSRefresh time.Duration
	// HTTPClient defaults to http.DefaultClient if nil.
	HTTPClient *http.Client
}

// Validator validates incoming bearer tokens.
type Validator struct {
	cfg ValidatorConfig

	mu        sync.RWMutex
	keys      map[string]*ecdsa.PublicKey
	fetchedAt time.Time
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
	UserID uuid.UUID
	Scope  string
}

// HasScope reports whether the token carries the given scope.
func (c Claims) HasScope(s string) bool {
	for _, t := range strings.Fields(c.Scope) {
		if t == s {
			return true
		}
	}
	return false
}

// Validate verifies signature + iss/aud/exp and returns the parsed Claims.
func (v *Validator) Validate(ctx context.Context, tokenStr string) (Claims, error) {
	tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		return v.keyForKid(ctx, kid)
	})
	if err != nil {
		return Claims{}, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || !tok.Valid {
		return Claims{}, fmt.Errorf("invalid claims")
	}

	if iss, _ := claims["iss"].(string); iss != v.cfg.ExpectedIssuer {
		return Claims{}, fmt.Errorf("issuer mismatch: %q", iss)
	}
	if aud, _ := claims["aud"].(string); aud != v.cfg.ExpectedAudience {
		return Claims{}, fmt.Errorf("audience mismatch: %q", aud)
	}

	userIDStr, _ := claims["user_id"].(string)
	uid, err := uuid.Parse(userIDStr)
	if err != nil {
		return Claims{}, fmt.Errorf("user_id parse: %w", err)
	}

	scope, _ := claims["scope"].(string)
	return Claims{UserID: uid, Scope: scope}, nil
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
	return nil, fmt.Errorf("kid %q not in JWKS", kid)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.cfg.JWKSURL, nil)
	if err != nil {
		return fmt.Errorf("jwks request: %w", err)
	}
	resp, err := v.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("jwks fetch: %w", err)
	}
	if resp == nil {
		return fmt.Errorf("jwks fetch: nil response")
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("jwks read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d: %s", resp.StatusCode, body)
	}

	var raw jwksRaw
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("jwks decode: %w", err)
	}

	next := make(map[string]*ecdsa.PublicKey, len(raw.Keys))
	for _, k := range raw.Keys {
		if k.Kty != "EC" || k.Crv != "P-521" {
			continue
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return fmt.Errorf("jwks x decode: %w", err)
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return fmt.Errorf("jwks y decode: %w", err)
		}
		next[k.Kid] = &ecdsa.PublicKey{
			Curve: elliptic.P521(),
			X:     new(big.Int).SetBytes(xb),
			Y:     new(big.Int).SetBytes(yb),
		}
	}

	v.mu.Lock()
	v.keys = next
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}
