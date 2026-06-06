// Package mcpserver implements slowmonster's MCP Resource Server.
package mcpserver

import (
	"errors"
	"strings"

	"github.com/spf13/viper"
)

var (
	errPublicURLRequired = errors.New("SLOWMCP_PUBLIC_URL is required")
	errASIssuerRequired  = errors.New("SLOWMCP_AS_ISSUER is required")
	errGRPCHostRequired  = errors.New("SLOWMCP_GRPC_HOST is required")
	errGRPCPortRequired  = errors.New("SLOWMCP_GRPC_PORT is required")
)

// Config holds the runtime configuration for the MCP server.
type Config struct {
	Listen          string
	PublicURL       string
	ASIssuer        string
	ASMetadataURL   string
	JWKSURL         string
	GRPCHost        string
	TLSCert         string
	TLSKey          string
	ScopesSupported []string
	GRPCPort        int
	GRPCSkipTLS     bool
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
		return Config{}, errPublicURLRequired
	}

	if cfg.ASIssuer == "" {
		return Config{}, errASIssuerRequired
	}

	if cfg.GRPCHost == "" {
		return Config{}, errGRPCHostRequired
	}

	if cfg.GRPCPort == 0 {
		return Config{}, errGRPCPortRequired
	}

	cfg.ASMetadataURL = strings.TrimRight(cfg.ASIssuer, "/") + "/.well-known/oauth-authorization-server"
	cfg.JWKSURL = strings.TrimRight(cfg.ASIssuer, "/") + "/oauth/jwks"

	return cfg, nil
}
