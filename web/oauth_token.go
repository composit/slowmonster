package web

import (
	"encoding/json"
	"errors"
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
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

const accessTokenLifetime = time.Hour

const grantTypeDeviceCodeForm = "urn:ietf:params:oauth:grant-type:device_code"

func (h *handlers) oauthToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOAuthError(w, http.StatusMethodNotAllowed, "invalid_request", "POST required")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "form parse")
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
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "device_code, authorization_code, or refresh_token required")
	}
}

func (h *handlers) oauthTokenAuthCode(w http.ResponseWriter, r *http.Request) {
	codePlain := r.FormValue("code")
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	verifier := r.FormValue("code_verifier")
	clientSecret := r.FormValue("client_secret")

	if codePlain == "" || clientID == "" || redirectURI == "" || verifier == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "missing required parameter")
		return
	}

	client, err := oauth.LookupByID(r.Context(), clientID)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client", "unknown client_id")
		return
	}

	if client.TokenEndpointAuthMethod != "none" && !client.VerifyClientSecret(clientSecret) {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "client authentication failed")
		return
	}

	code, err := oauth.RedeemAuthzCode(r.Context(), codePlain)
	if err != nil {
		switch {
		case errors.Is(err, oauth.ErrCodeNotFound):
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "code not found")
		case errors.Is(err, oauth.ErrCodeExpired):
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "code expired")
		default:
			slog.ErrorContext(r.Context(), "oauth token redeem", "error", err)
			writeOAuthError(w, http.StatusInternalServerError, "server_error", "redeem failed")
		}
		return
	}

	if code.ClientID != clientID || code.RedirectURI != redirectURI {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "code does not match client/redirect")
		return
	}

	if !oauth.VerifyS256(verifier, code.CodeChallenge) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")
		return
	}

	h.issueTokenPair(w, r, code.UserID, clientID, code.Scope, code.Resource)
}

func (h *handlers) oauthTokenRefresh(w http.ResponseWriter, r *http.Request) {
	rtPlain := r.FormValue("refresh_token")
	clientID := r.FormValue("client_id")
	clientSecret := r.FormValue("client_secret")

	if rtPlain == "" || clientID == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "missing required parameter")
		return
	}

	client, err := oauth.LookupByID(r.Context(), clientID)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client", "unknown client_id")
		return
	}
	if client.TokenEndpointAuthMethod != "none" && !client.VerifyClientSecret(clientSecret) {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "client authentication failed")
		return
	}

	rotated, newRT, err := oauth.RotateRefreshToken(r.Context(), rtPlain)
	if err != nil {
		switch {
		case errors.Is(err, oauth.ErrRefreshTokenNotFound):
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token not found")
		case errors.Is(err, oauth.ErrRefreshTokenExpired):
			writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token expired")
		default:
			slog.ErrorContext(r.Context(), "oauth token refresh", "error", err)
			writeOAuthError(w, http.StatusInternalServerError, "server_error", "refresh failed")
		}
		return
	}

	if rotated.ClientID != clientID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token does not match client")
		return
	}

	access, err := h.mintAccess(r, rotated.UserID, rotated.Scope, rotated.Resource)
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth token mint access", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "mint failed")
		return
	}

	writeTokenResponse(w, tokenResponse{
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
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "mint failed")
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
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "refresh issue failed")
		return
	}

	writeTokenResponse(w, tokenResponse{
		AccessToken:  access,
		TokenType:    "Bearer",
		ExpiresIn:    int64(accessTokenLifetime.Seconds()),
		RefreshToken: refresh,
		Scope:        scope,
	})
}

func (h *handlers) mintAccess(r *http.Request, userID uuid.UUID, scope, audience string) (string, error) {
	return auth.MintOAuthAccess(r.Context(), auth.OAuthAccessInput{
		UserID:         userID,
		Issuer:         h.issuer.URL,
		Audience:       audience,
		Scope:          scope,
		Lifetime:       accessTokenLifetime,
		PrivateKeyFile: h.privateKeyFile,
	})
}

func writeTokenResponse(w http.ResponseWriter, resp tokenResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	_ = json.NewEncoder(w).Encode(resp)
}
