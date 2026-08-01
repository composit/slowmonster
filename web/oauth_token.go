package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
}

const accessTokenLifetime = time.Hour

const grantTypeDeviceCodeForm = "urn:ietf:params:oauth:grant-type:device_code"

func (h *handlers) oauthToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOAuthError(r.Context(), w, http.StatusMethodNotAllowed, "invalid_request", "POST required")

		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	if err := r.ParseForm(); err != nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "form parse")

		return
	}

	switch r.FormValue("grant_type") {
	case grantTypeDeviceCodeForm:
		h.oauthTokenDeviceCode(w, r)
	case "authorization_code":
		h.oauthTokenAuthCode(w, r)
	case "refresh_token":
		h.oauthTokenRefresh(w, r)
	default:
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "unsupported_grant_type", "device_code, authorization_code, or refresh_token required")
	}
}

// authenticateClient looks up the client and verifies its secret (unless the
// client is registered with auth method "none"). ok is false when an error
// response has already been written.
func (h *handlers) authenticateClient(
	w http.ResponseWriter, r *http.Request, clientID, clientSecret string,
) bool {
	client, err := oauth.LookupByID(r.Context(), clientID)
	if err != nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_client", "unknown client_id")

		return false
	}

	if client.TokenEndpointAuthMethod != "none" && !client.VerifyClientSecret(clientSecret) {
		writeOAuthError(r.Context(), w, http.StatusUnauthorized, "invalid_client", "client authentication failed")

		return false
	}

	return true
}

func (h *handlers) oauthTokenAuthCode(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	codePlain := r.FormValue("code")
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	verifier := r.FormValue("code_verifier")
	clientSecret := r.FormValue("client_secret")

	if codePlain == "" || clientID == "" || redirectURI == "" || verifier == "" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "missing required parameter")

		return
	}

	if !h.authenticateClient(w, r, clientID, clientSecret) {
		return
	}

	code, ok := h.redeemAuthCode(w, r, codePlain, clientID, redirectURI, verifier)
	if !ok {
		return
	}

	h.issueTokenPair(w, r, code.UserID, clientID, code.Scope, code.Resource)
}

// redeemAuthCode redeems the authorization code and verifies it matches the
// presented client, redirect URI, and PKCE verifier. ok is false when an error
// response has already been written.
func (h *handlers) redeemAuthCode(
	w http.ResponseWriter, r *http.Request, codePlain, clientID, redirectURI, verifier string,
) (oauth.AuthzCode, bool) {
	code, err := oauth.RedeemAuthzCode(r.Context(), codePlain)
	if err != nil {
		switch {
		case errors.Is(err, oauth.ErrCodeNotFound):
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_grant", "code not found or expired")
		default:
			slog.ErrorContext(r.Context(), "oauth token redeem", "error", err)
			writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "redeem failed")
		}

		return code, false
	}

	if code.ClientID != clientID || code.RedirectURI != redirectURI {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_grant", "code does not match client/redirect")

		return code, false
	}

	if !oauth.VerifyS256(verifier, code.CodeChallenge) {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")

		return code, false
	}

	return code, true
}

func (h *handlers) oauthTokenRefresh(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	rtPlain := r.FormValue("refresh_token")
	clientID := r.FormValue("client_id")
	clientSecret := r.FormValue("client_secret")

	if rtPlain == "" || clientID == "" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "missing required parameter")

		return
	}

	if !h.authenticateClient(w, r, clientID, clientSecret) {
		return
	}

	rotated, newRT, err := oauth.RotateRefreshToken(r.Context(), rtPlain, clientID)
	if err != nil {
		switch {
		case errors.Is(err, oauth.ErrRefreshTokenNotFound):
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_grant", "refresh token not found")
		case errors.Is(err, oauth.ErrRefreshTokenExpired):
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_grant", "refresh token expired")
		default:
			slog.ErrorContext(r.Context(), "oauth token refresh", "error", err)
			writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "refresh failed")
		}

		return
	}

	access, err := h.mintAccess(r, rotated.UserID, rotated.Scope, rotated.Resource)
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth token mint access", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "mint failed")

		return
	}

	writeTokenResponse(r.Context(), w, tokenResponse{
		AccessToken:  access,
		TokenType:    "Bearer",
		ExpiresIn:    int64(accessTokenLifetime.Seconds()),
		RefreshToken: newRT,
		Scope:        rotated.Scope,
	})
}

func (h *handlers) issueTokenPair(w http.ResponseWriter, r *http.Request, userID uuid.UUID, clientID, scope, resource string) {
	access, err := h.mintAccess(r, userID, scope, resource)
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth issue mint access", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "mint failed")

		return
	}

	refresh, err := oauth.IssueRefreshToken(r.Context(), oauth.RefreshTokenInput{
		ClientID: clientID,
		UserID:   userID,
		Scope:    scope,
		Resource: resource,
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth issue refresh", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "refresh issue failed")

		return
	}

	writeTokenResponse(r.Context(), w, tokenResponse{
		AccessToken:  access,
		TokenType:    "Bearer",
		ExpiresIn:    int64(accessTokenLifetime.Seconds()),
		RefreshToken: refresh,
		Scope:        scope,
	})
}

func (h *handlers) mintAccess(r *http.Request, userID uuid.UUID, scope, audience string) (string, error) {
	token, err := auth.MintOAuthAccess(r.Context(), auth.OAuthAccessInput{
		UserID:         userID,
		Issuer:         h.issuer.URL,
		Audience:       audience,
		Scope:          scope,
		Lifetime:       accessTokenLifetime,
		PrivateKeyFile: h.privateKeyFile,
	})
	if err != nil {
		return "", fmt.Errorf("minting oauth access token: %w", err)
	}

	return token, nil
}

func writeTokenResponse(ctx context.Context, w http.ResponseWriter, resp tokenResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	//nolint:gosec // G117: access/refresh tokens are the intended payload of the OAuth token endpoint response.
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		slog.ErrorContext(ctx, "encoding token response", "error", err)
	}
}
