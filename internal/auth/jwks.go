package auth

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

var (
	// ErrNilPublicKey is returned when a nil public key is passed to JWKS.
	ErrNilPublicKey = errors.New("nil public key")
	// ErrNotP521 is returned when the public key is not on the P-521 curve.
	ErrNotP521 = errors.New("expected P-521 curve")
	// ErrUnexpectedKeyLength is returned when the encoded public key has an unexpected length.
	ErrUnexpectedKeyLength = errors.New("unexpected key length")
)

// p521BitSize is the bit size of the P-521 elliptic curve.
const p521BitSize = 521

type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	X   string `json:"x"`
	Y   string `json:"y"`
	Use string `json:"use"`
	Alg string `json:"alg"`
}

type jwks struct {
	Keys []jwk `json:"keys"`
}

// JWKS renders a single-key JWKS for the given P-521 public key. Returns
// the JSON body, the deterministic kid (sha256 over X||Y, base64url-no-pad), and any error.
func JWKS(pub *ecdsa.PublicKey) ([]byte, string, error) { //nolint:gocritic // unnamedResult: (body, kid, error) result types are self-evident
	if pub == nil || pub.Curve == nil {
		return nil, "", fmt.Errorf("auth.JWKS: %w", ErrNilPublicKey)
	}

	if pub.Curve.Params().BitSize != p521BitSize {
		return nil, "", fmt.Errorf("auth.JWKS: %w: got %d-bit curve", ErrNotP521, pub.Curve.Params().BitSize)
	}

	// Convert to crypto/ecdh to extract coordinates without using the
	// deprecated ecdsa.PublicKey.X / .Y fields (deprecated in Go 1.26).
	// ecdh.PublicKey.Bytes() returns the uncompressed point: 04 || X || Y,
	// each coordinate zero-padded to 66 bytes for P-521.
	ecdhPub, err := pub.ECDH()
	if err != nil {
		return nil, "", fmt.Errorf("auth.JWKS: convert to ecdh: %w", err)
	}

	raw := ecdhPub.Bytes() // 1 + 66 + 66 = 133 bytes for P-521
	if len(raw) != 133 {   //nolint:mnd // P-521 uncompressed point is always 133 bytes
		return nil, "", fmt.Errorf("auth.JWKS: %w: %d", ErrUnexpectedKeyLength, len(raw))
	}

	xb := raw[1:67]
	yb := raw[67:133]

	xs := base64.RawURLEncoding.EncodeToString(xb)
	ys := base64.RawURLEncoding.EncodeToString(yb)

	hash := sha256.Sum256(append(append([]byte{}, xb...), yb...))
	kid := base64.RawURLEncoding.EncodeToString(hash[:])

	body, err := json.Marshal(jwks{
		Keys: []jwk{{
			Kty: "EC",
			Crv: "P-521",
			Kid: kid,
			X:   xs,
			Y:   ys,
			Use: "sig",
			Alg: "ES512",
		}},
	})
	if err != nil {
		return nil, "", fmt.Errorf("auth.JWKS: marshal: %w", err)
	}

	return body, kid, nil
}
