package auth_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

func TestMintOAuthAccess_ClaimsAndSignature(t *testing.T) {
	t.Parallel()

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	dir := t.TempDir()
	privPath := filepath.Join(dir, "private.pem")
	if err := writePKCS8(privPath, priv); err != nil {
		t.Fatalf("write key: %v", err)
	}

	userID := uuid.New()
	tokenStr, err := auth.MintOAuthAccess(context.Background(), auth.OAuthAccessInput{
		UserID:         userID,
		Issuer:         "https://slowmonster.test/",
		Audience:       "https://mcp.test/",
		Scope:          "slowmo.read slowmo.write",
		Lifetime:       time.Hour,
		PrivateKeyFile: privPath,
	})
	if err != nil {
		t.Fatalf("MintOAuthAccess: %v", err)
	}

	tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		return &priv.PublicKey, nil
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("claims type %T", tok.Claims)
	}

	if claims["iss"] != "https://slowmonster.test/" {
		t.Fatalf("iss = %v", claims["iss"])
	}
	if claims["aud"] != "https://mcp.test/" {
		t.Fatalf("aud = %v", claims["aud"])
	}
	if claims["sub"] != userID.String() {
		t.Fatalf("sub = %v want %v", claims["sub"], userID.String())
	}
	if claims["user_id"] != userID.String() {
		t.Fatalf("user_id = %v want %v", claims["user_id"], userID.String())
	}
	if claims["scope"] != "slowmo.read slowmo.write" {
		t.Fatalf("scope = %v", claims["scope"])
	}
}

func writePKCS8(path string, priv *ecdsa.PrivateKey) error {
	bytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}

	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: bytes})

	return os.WriteFile(path, pemBytes, 0o600)
}
