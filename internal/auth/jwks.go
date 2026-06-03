package auth

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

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
func JWKS(pub *ecdsa.PublicKey) ([]byte, string, error) {
	if pub == nil || pub.Curve == nil {
		return nil, "", fmt.Errorf("auth.JWKS: nil public key")
	}

	if pub.Curve.Params().BitSize != 521 {
		return nil, "", fmt.Errorf("auth.JWKS: expected P-521, got %d-bit curve", pub.Curve.Params().BitSize)
	}

	xb := paddedCoord(pub.X.Bytes(), 66)
	yb := paddedCoord(pub.Y.Bytes(), 66)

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

// paddedCoord left-pads coord with zero bytes so its length is exactly width.
// JWK requires fixed-width unsigned representations.
func paddedCoord(coord []byte, width int) []byte {
	if len(coord) >= width {
		return coord
	}

	out := make([]byte, width)
	copy(out[width-len(coord):], coord)

	return out
}
