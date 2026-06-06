package mcpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type protectedResourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
}

// resourceMetaHandler serves the RFC 9728 metadata document.
func resourceMetaHandler(cfg *Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		doc := protectedResourceMetadata{
			Resource:               cfg.PublicURL,
			AuthorizationServers:   []string{cfg.ASIssuer},
			ScopesSupported:        cfg.ScopesSupported,
			BearerMethodsSupported: []string{"header"},
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")

		if err := json.NewEncoder(w).Encode(doc); err != nil {
			slog.ErrorContext(r.Context(), "resource meta encode", "error", err)
		}
	}
}
