package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

func TestJWKS_SingleECP521Key(t *testing.T) { //nolint:cyclop // sequential field-by-field JWK assertions
	t.Parallel()

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("genkey: %v", err)
	}

	body, kid, err := auth.JWKS(&priv.PublicKey)
	if err != nil {
		t.Fatalf("JWKS: %v", err)
	}

	if kid == "" {
		t.Fatalf("kid empty")
	}

	var parsed struct {
		Keys []struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			Kid string `json:"kid"`
			X   string `json:"x"`
			Y   string `json:"y"`
			Use string `json:"use"`
			Alg string `json:"alg"`
		} `json:"keys"`
	}

	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(parsed.Keys) != 1 {
		t.Fatalf("want 1 key, got %d", len(parsed.Keys))
	}

	k := parsed.Keys[0]
	if k.Kty != "EC" || k.Crv != "P-521" || k.Use != "sig" || k.Alg != "ES512" {
		t.Fatalf("unexpected JWK shape: %+v", k)
	}

	if k.Kid != kid {
		t.Fatalf("kid mismatch: JWK %q vs returned %q", k.Kid, kid)
	}

	if k.X == "" || k.Y == "" {
		t.Fatalf("missing x/y")
	}
}

func TestJWKS_KidStableForSameKey(t *testing.T) {
	t.Parallel()

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("genkey: %v", err)
	}

	_, kid1, err := auth.JWKS(&priv.PublicKey)
	if err != nil {
		t.Fatalf("JWKS (first): %v", err)
	}

	_, kid2, err := auth.JWKS(&priv.PublicKey)
	if err != nil {
		t.Fatalf("JWKS (second): %v", err)
	}

	if kid1 != kid2 {
		t.Fatalf("kid not stable: %q vs %q", kid1, kid2)
	}
}
