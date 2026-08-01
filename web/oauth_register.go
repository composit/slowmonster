package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
)

type registerRequest struct {
	ClientName              string   `json:"client_name"`
	Scope                   string   `json:"scope,omitempty"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types,omitempty"`
}

type registerResponse struct {
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	Scope                   string   `json:"scope"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
}

type oauthError struct {
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

func writeOAuthError(ctx context.Context, w http.ResponseWriter, status int, code, desc string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(oauthError{Code: code, Description: desc}); err != nil {
		slog.ErrorContext(ctx, "encoding oauth error response", "error", err)
	}
}

// decodeRegisterRequest validates the request method, content type, and body.
// ok is false when an error response has already been written.
func decodeRegisterRequest(w http.ResponseWriter, r *http.Request) (registerRequest, bool) {
	var in registerRequest

	if r.Method != http.MethodPost {
		writeOAuthError(r.Context(), w, http.StatusMethodNotAllowed, "invalid_request", "POST required")

		return in, false
	}

	if ct := r.Header.Get("Content-Type"); ct != "application/json" && ct != "application/json; charset=utf-8" {
		writeOAuthError(r.Context(), w, http.StatusUnsupportedMediaType, "invalid_request", "Content-Type must be application/json")

		return in, false
	}

	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_client_metadata", "malformed JSON")

		return in, false
	}

	if in.ClientName == "" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_client_metadata", "client_name required")

		return in, false
	}

	if len(in.RedirectURIs) == 0 {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris required")

		return in, false
	}

	return in, true
}

func (h *handlers) oauthRegister(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeRegisterRequest(w, r)
	if !ok {
		return
	}

	client, secret, err := oauth.Register(r.Context(), oauth.Registration{
		Name:                    in.ClientName,
		RedirectURIs:            in.RedirectURIs,
		GrantTypes:              in.GrantTypes,
		Scope:                   in.Scope,
		TokenEndpointAuthMethod: in.TokenEndpointAuthMethod,
	})
	if err != nil {
		if errors.Is(err, oauth.ErrInvalidScope) {
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_scope", err.Error())

			return
		}

		slog.ErrorContext(r.Context(), "oauth register", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "registration failed")

		return
	}

	resp := registerResponse{
		ClientID:                client.ClientID,
		ClientSecret:            secret,
		ClientIDIssuedAt:        client.CreatedAt.Unix(),
		RedirectURIs:            client.RedirectURIs,
		GrantTypes:              client.GrantTypes,
		Scope:                   client.Scope,
		TokenEndpointAuthMethod: client.TokenEndpointAuthMethod,
		ClientName:              client.Name,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	//nolint:gosec // G117: client_secret is intentionally returned per RFC 7591 dynamic client registration.
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		slog.ErrorContext(r.Context(), "oauth register encode", "error", err)
	}
}
