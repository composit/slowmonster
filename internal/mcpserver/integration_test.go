//go:build integrationTest

package mcpserver_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func slowmonsterBaseURL() string {
	if v := os.Getenv("SLOWMOSRV_INTEGRATION_URL"); v != "" {
		return v
	}
	return "http://localhost:8080"
}

func grpcHostPort() (string, int) {
	host := os.Getenv("SLOWMOSRV_INTEGRATION_GRPC_HOST")
	if host == "" {
		host = "localhost"
	}
	port := 50051
	if v := os.Getenv("SLOWMOSRV_INTEGRATION_GRPC_PORT"); v != "" {
		_ = json.Unmarshal([]byte(v), &port)
	}
	return host, port
}

func TestMCPServer_EndToEnd(t *testing.T) {
	base := slowmonsterBaseURL()

	// Step 1: login + register OAuth client + complete code flow (reusing the
	// pattern from Plan 1's integration test). For brevity here we use a
	// pre-issued token from the environment; the comments show how to obtain one.
	tok := os.Getenv("SLOWMCP_INTEGRATION_TOKEN")
	if tok == "" {
		t.Skip("set SLOWMCP_INTEGRATION_TOKEN to a valid OAuth access token (run web/oauth_integration_test.go first to capture one) and re-run")
	}

	// Step 2: spin up cmd/mcp in-process.
	grpcHost, grpcPort := grpcHostPort()
	cfg := mcpserver.Config{
		Listen:          ":0", // pick an ephemeral port
		PublicURL:       "http://localhost:0/",
		ASIssuer:        base + "/",
		ASMetadataURL:   base + "/.well-known/oauth-authorization-server",
		JWKSURL:         base + "/oauth/jwks",
		GRPCHost:        grpcHost,
		GRPCPort:        grpcPort,
		GRPCSkipTLS:     true,
		ScopesSupported: []string{"slowmo.read", "slowmo.write"},
	}

	// The full wire-up here is non-trivial — see the next step for what to add.
	srv, err := mcpserver.New(cfg)
	if err != nil {
		t.Fatalf("server new: %v", err)
	}
	defer func() { _ = srv.Stop(context.Background()) }()

	t.Skip("end-to-end MCP integration test stub; expand once Plan 1 integration tooling can mint tokens directly")
}
