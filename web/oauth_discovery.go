package web

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
)

// oauthDiscovery serves the RFC 8414 AS metadata document.
func (h *handlers) oauthDiscovery(w http.ResponseWriter, r *http.Request) {
	meta := oauth.BuildMetadata(oauth.MetadataInput{
		Issuer:          h.issuer.URL,
		BaseURL:         h.issuer.BaseURL,
		ScopesSupported: h.issuer.ScopesSupported,
	})

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")

	if err := json.NewEncoder(w).Encode(meta); err != nil {
		slog.ErrorContext(r.Context(), "oauth discovery encode", "error", err)
	}
}

// oauthJWKS serves the JWKS containing the signing public key.
// h.publicKey is already typed as *ecdsa.PublicKey in handlers.go.
func (h *handlers) oauthJWKS(w http.ResponseWriter, r *http.Request) {
	body, _, err := auth.JWKS(h.publicKey)
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth jwks render", "error", err)
		http.Error(w, "internal", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")

	if _, err := w.Write(body); err != nil {
		slog.ErrorContext(r.Context(), "oauth jwks write", "error", err)
	}
}
