// Package mcpserver implements slowmonster's MCP Resource Server.
package mcpserver

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config holds the runtime configuration for the MCP server.
type Config struct {
	Listen          string // bind address, e.g. ":9090"
	PublicURL       string // external base URL, e.g. "https://mcp.example.com/"
	ASIssuer        string // OAuth issuer URL the AS publishes
	ASMetadataURL   string // .well-known/oauth-authorization-server URL (derived from ASIssuer)
	JWKSURL         string // JWKS URL (also derivable)
	GRPCHost        string
	GRPCPort        int
	GRPCSkipTLS     bool
	TLSCert         string
	TLSKey          string
	ScopesSupported []string
}

// Load reads SLOWMCP_* env vars into a Config. Required fields are validated.
func Load() (Config, error) {
	v := viper.New()
	v.SetEnvPrefix("SLOWMCP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	v.SetDefault("listen", ":9090")
	v.SetDefault("grpc.skip_tls", false)
	v.SetDefault("scopes_supported", []string{"slowmo.read", "slowmo.write"})

	cfg := Config{
		Listen:          v.GetString("listen"),
		PublicURL:       strings.TrimRight(v.GetString("public_url"), "/") + "/",
		ASIssuer:        v.GetString("as_issuer"),
		GRPCHost:        v.GetString("grpc.host"),
		GRPCPort:        v.GetInt("grpc.port"),
		GRPCSkipTLS:     v.GetBool("grpc.skip_tls"),
		TLSCert:         v.GetString("tls.cert"),
		TLSKey:          v.GetString("tls.key"),
		ScopesSupported: v.GetStringSlice("scopes_supported"),
	}

	if cfg.PublicURL == "/" {
		return Config{}, fmt.Errorf("SLOWMCP_PUBLIC_URL is required")
	}
	if cfg.ASIssuer == "" {
		return Config{}, fmt.Errorf("SLOWMCP_AS_ISSUER is required")
	}
	if cfg.GRPCHost == "" {
		return Config{}, fmt.Errorf("SLOWMCP_GRPC_HOST is required")
	}
	if cfg.GRPCPort == 0 {
		return Config{}, fmt.Errorf("SLOWMCP_GRPC_PORT is required")
	}

	cfg.ASMetadataURL = strings.TrimRight(cfg.ASIssuer, "/") + "/.well-known/oauth-authorization-server"
	cfg.JWKSURL = strings.TrimRight(cfg.ASIssuer, "/") + "/oauth/jwks"

	return cfg, nil
}
