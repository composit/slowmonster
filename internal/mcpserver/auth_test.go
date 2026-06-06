package mcpserver_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

// jwksTestServer spins up an httptest.Server that publishes a JWKS for the
// given public key. Returns the server URL.
func jwksTestServer(t *testing.T, pub *ecdsa.PublicKey) *httptest.Server {
	t.Helper()

	body, _, err := auth.JWKS(pub)
	if err != nil {
		t.Fatalf("auth.JWKS: %v", err)
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if _, werr := w.Write(body); werr != nil {
			t.Errorf("write jwks: %v", werr)
		}
	}))
}

// mintFor returns a freshly signed token for the given audience/scope.
func mintFor(t *testing.T, privPath, iss, aud, scope string) string {
	t.Helper()

	tok, err := auth.MintOAuthAccess(t.Context(), auth.OAuthAccessInput{
		UserID:         uuid.New(),
		Issuer:         iss,
		Audience:       aud,
		Scope:          scope,
		Lifetime:       time.Hour,
		PrivateKeyFile: privPath,
	})
	if err != nil {
		t.Fatalf("MintOAuthAccess: %v", err)
	}

	return tok
}

func writePKCS8(t *testing.T, priv *ecdsa.PrivateKey) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "private.pem")

	bytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: bytes})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	return path
}

func TestValidator_GoldenPath(t *testing.T) {
	t.Parallel()

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("genkey: %v", err)
	}

	jwks := jwksTestServer(t, &priv.PublicKey)
	defer jwks.Close()

	privPath := writePKCS8(t, priv)

	v := mcpserver.NewValidator(mcpserver.ValidatorConfig{
		ExpectedIssuer:   "https://as.test/",
		ExpectedAudience: "https://mcp.test/",
		JWKSURL:          jwks.URL,
	})

	tok := mintFor(t, privPath, "https://as.test/", "https://mcp.test/", "slowmo.read slowmo.write")

	claims, err := v.Validate(t.Context(), tok)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}

	if claims.UserID == uuid.Nil {
		t.Fatalf("UserID empty")
	}

	if !claims.HasScope("slowmo.read") {
		t.Fatalf("missing scope slowmo.read")
	}

	if !claims.HasScope("slowmo.write") {
		t.Fatalf("missing scope slowmo.write")
	}

	if claims.HasScope("billing.write") {
		t.Fatalf("unexpected scope billing.write")
	}
}

func TestValidator_WrongAudience(t *testing.T) {
	t.Parallel()

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa.GenerateKey: %v", err)
	}

	jwks := jwksTestServer(t, &priv.PublicKey)
	defer jwks.Close()

	privPath := writePKCS8(t, priv)

	v := mcpserver.NewValidator(mcpserver.ValidatorConfig{
		ExpectedIssuer:   "https://as.test/",
		ExpectedAudience: "https://mcp.test/",
		JWKSURL:          jwks.URL,
	})

	tok := mintFor(t, privPath, "https://as.test/", "https://other.test/", "slowmo.read")

	_, err = v.Validate(t.Context(), tok)
	if err == nil || !strings.Contains(err.Error(), "audience") {
		t.Fatalf("expected audience error, got %v", err)
	}
}

func TestValidator_WrongSigner(t *testing.T) {
	t.Parallel()

	// JWKS serves keyA; the token is signed by keyB. Validation must fail.
	keyA, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa.GenerateKey: %v", err)
	}

	keyB, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa.GenerateKey: %v", err)
	}

	jwks := jwksTestServer(t, &keyA.PublicKey)
	defer jwks.Close()

	privPath := writePKCS8(t, keyB)

	v := mcpserver.NewValidator(mcpserver.ValidatorConfig{
		ExpectedIssuer:   "https://as.test/",
		ExpectedAudience: "https://mcp.test/",
		JWKSURL:          jwks.URL,
	})

	tok := mintFor(t, privPath, "https://as.test/", "https://mcp.test/", "slowmo.read")

	if _, err := v.Validate(t.Context(), tok); err == nil {
		t.Fatalf("validation must fail when signer key is not in JWKS")
	}
}

func TestForwardBearerUnary_AttachesToken(t *testing.T) {
	t.Parallel()

	ctx := mcpserver.ContextWithBearer(t.Context(), "tok-abc")

	var captured metadata.MD

	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		captured = md

		return nil
	}

	if err := mcpserver.ForwardBearerUnary(ctx, "/foo/Bar", nil, nil, nil, invoker); err != nil {
		t.Fatalf("forwardBearerUnary: %v", err)
	}

	got := captured.Get("token")
	if len(got) != 1 || got[0] != "tok-abc" {
		t.Fatalf("token metadata = %v, want [tok-abc]", got)
	}
}

func TestForwardBearerUnary_NoTokenInContext(t *testing.T) {
	t.Parallel()

	called := false
	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		called = true

		if len(md.Get("token")) != 0 {
			t.Fatalf("expected no token metadata, got %v", md.Get("token"))
		}

		return nil
	}

	if err := mcpserver.ForwardBearerUnary(t.Context(), "/foo/Bar", nil, nil, nil, invoker); err != nil {
		t.Fatalf("forwardBearerUnary: %v", err)
	}

	if !called {
		t.Fatalf("invoker was not called")
	}
}
