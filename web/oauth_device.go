package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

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
		h.serverError(r.Context(), w, "creating device code", err)

		return
	}

	verifBase := h.publicHTTPBaseURL + "/activate"
	resp := deviceCodeResponse{
		DeviceCode:              result.DeviceCodePlain,
		UserCode:                devicecodes.FormatUserCode(result.UserCodePlain),
		VerificationURI:         verifBase,
		VerificationURIComplete: verifBase + "?code=" + devicecodes.FormatUserCode(result.UserCodePlain),
		ExpiresIn:               int(devicecodes.DeviceCodeTTL.Seconds()),
		Interval:                h.pollIntervalSeconds,
	}

	slog.InfoContext(
		r.Context(), "device code created",
		"event", "device_code_create",
		"user_code", result.UserCodePlain,
		"client_name", body.ClientName,
	)

	writeJSON(r.Context(), w, resp)
}

type tokenSuccess struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

func (h *handlers) oauthTokenDeviceCode(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	deviceCode := r.FormValue("device_code")
	if deviceCode == "" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "")

		return
	}

	hash := devicecodes.HashDeviceCode(deviceCode)

	row, ok := h.lookupDeviceCode(w, r, hash)
	if !ok {
		return
	}

	if blocked := h.guardDevicePoll(r.Context(), w, hash); blocked {
		return
	}

	if row.ApprovedAt == nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "authorization_pending", "")

		return
	}

	h.completeDeviceToken(w, r, row.ID, hash)
}

// lookupDeviceCode loads the device-code row, translating not-found / expired /
// denied states into the appropriate OAuth error response. ok is false when a
// response has already been written.
func (h *handlers) lookupDeviceCode(
	w http.ResponseWriter, r *http.Request, hash []byte,
) (devicecodes.DeviceCode, bool) {
	row, err := devicecodes.LookupByDeviceCodeHash(r.Context(), hash)
	switch {
	case errors.Is(err, devicecodes.ErrNotFound):
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "expired_token", "")

		return row, false
	case errors.Is(err, devicecodes.ErrExpired):
		h.deleteDeviceCode(r, row.ID, hash)
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "expired_token", "")

		return row, false
	case errors.Is(err, devicecodes.ErrAlreadyDenied):
		h.deleteDeviceCode(r, row.ID, hash)
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "access_denied", "")

		return row, false
	case err != nil:
		h.serverError(r.Context(), w, "looking up device code", err)

		return row, false
	}

	return row, true
}

// deleteDeviceCode removes a spent device-code row and forgets its poll guard.
func (h *handlers) deleteDeviceCode(r *http.Request, id uuid.UUID, hash []byte) {
	if delErr := devicecodes.DeleteByID(r.Context(), id); delErr != nil {
		slog.WarnContext(r.Context(), "deleting device code", "error", delErr)
	}

	h.pollGuard.Forget(string(hash))
}

// guardDevicePoll enforces the polling interval. It returns true (and writes a
// slow_down response) when the caller is polling too fast.
func (h *handlers) guardDevicePoll(ctx context.Context, w http.ResponseWriter, hash []byte) bool {
	if ok, _ := h.pollGuard.Allow(string(hash)); !ok {
		h.pollGuard.Bump(string(hash))
		writeOAuthError(ctx, w, http.StatusBadRequest, "slow_down", "")

		return true
	}

	h.pollGuard.Recorded(string(hash))

	return false
}

// completeDeviceToken redeems an approved device code and returns the access token.
func (h *handlers) completeDeviceToken(w http.ResponseWriter, r *http.Request, rowID uuid.UUID, hash []byte) {
	plain, tok, redeemErr := devicecodes.RedeemTx(r.Context(), rowID)
	if redeemErr != nil {
		switch {
		case errors.Is(redeemErr, devicecodes.ErrExpired):
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "expired_token", "")
		case errors.Is(redeemErr, devicecodes.ErrAlreadyDenied):
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "access_denied", "")
		case errors.Is(redeemErr, devicecodes.ErrNotFound):
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "expired_token", "")
		default:
			h.serverError(r.Context(), w, "redeeming device code", redeemErr)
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

	writeJSON(r.Context(), w, tokenSuccess{
		AccessToken: plain,
		TokenType:   "bearer",
	})
}
