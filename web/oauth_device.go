package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

type deviceCodeRequest struct {
	ClientName string `json:"client_name"`
}

type deviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

func (h *handlers) oauthDeviceCode(w http.ResponseWriter, r *http.Request) {
	var body deviceCodeRequest

	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}

	result, err := devicecodes.Create(r.Context(), body.ClientName)
	if err != nil {
		h.serverError(w, "creating device code", err)
		return
	}

	verifBase := h.publicHTTPBaseURL + "/activate"
	resp := deviceCodeResponse{
		DeviceCode:              result.DeviceCodePlain,
		UserCode:                devicecodes.FormatUserCode(result.UserCodePlain),
		VerificationURI:         verifBase,
		VerificationURIComplete: verifBase + "?code=" + devicecodes.FormatUserCode(result.UserCodePlain),
		ExpiresIn:               int(devicecodes.DeviceCodeTTL.Seconds()),
		Interval:                int(h.pollIntervalSeconds),
	}

	slog.InfoContext(
		r.Context(), "device code created",
		"event", "device_code_create",
		"user_code", result.UserCodePlain,
		"client_name", body.ClientName,
	)

	writeJSON(w, http.StatusOK, resp)
}

const grantTypeDeviceCode = "urn:ietf:params:oauth:grant-type:device_code"

type tokenRequest struct {
	GrantType  string `json:"grant_type"`
	DeviceCode string `json:"device_code"`
}

type tokenSuccess struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

func (h *handlers) oauthToken(w http.ResponseWriter, r *http.Request) {
	var body tokenRequest

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if body.GrantType != grantTypeDeviceCode {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "")
		return
	}

	if body.DeviceCode == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}

	hash := devicecodes.HashDeviceCode(body.DeviceCode)

	row, err := devicecodes.LookupByDeviceCodeHash(r.Context(), hash)
	switch {
	case errors.Is(err, devicecodes.ErrNotFound):
		writeOAuthError(w, http.StatusBadRequest, "expired_token", "")
		return
	case errors.Is(err, devicecodes.ErrExpired):
		_ = devicecodes.DeleteByID(r.Context(), row.ID)
		h.pollGuard.Forget(string(hash))
		writeOAuthError(w, http.StatusBadRequest, "expired_token", "")
		return
	case errors.Is(err, devicecodes.ErrAlreadyDenied):
		_ = devicecodes.DeleteByID(r.Context(), row.ID)
		h.pollGuard.Forget(string(hash))
		writeOAuthError(w, http.StatusBadRequest, "access_denied", "")
		return
	case err != nil:
		h.serverError(w, "looking up device code", err)
		return
	}

	if ok, _ := h.pollGuard.Allow(string(hash)); !ok {
		h.pollGuard.Bump(string(hash))
		writeOAuthError(w, http.StatusBadRequest, "slow_down", "")

		return
	}

	h.pollGuard.Recorded(string(hash))

	if row.ApprovedAt == nil {
		writeOAuthError(w, http.StatusBadRequest, "authorization_pending", "")
		return
	}

	plain, tok, redeemErr := devicecodes.RedeemTx(r.Context(), row.ID)
	if redeemErr != nil {
		switch {
		case errors.Is(redeemErr, devicecodes.ErrExpired):
			writeOAuthError(w, http.StatusBadRequest, "expired_token", "")
		case errors.Is(redeemErr, devicecodes.ErrAlreadyDenied):
			writeOAuthError(w, http.StatusBadRequest, "access_denied", "")
		case errors.Is(redeemErr, devicecodes.ErrNotFound):
			writeOAuthError(w, http.StatusBadRequest, "expired_token", "")
		default:
			h.serverError(w, "redeeming device code", redeemErr)
		}

		return
	}

	h.pollGuard.Forget(string(hash))

	slog.InfoContext(
		r.Context(), "cli token issued",
		"event", "cli_token_issue",
		"cli_token_id", tok.ID,
		"user_id", tok.UserID,
	)

	writeJSON(w, http.StatusOK, tokenSuccess{
		AccessToken: plain,
		TokenType:   "bearer",
	})
}
