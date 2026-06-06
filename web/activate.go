package web

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

func (h *handlers) activatePage(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")

	h.render(w, r, "activate.html", pageData{
		Title:    "Activate device",
		UserCode: devicecodes.FormatUserCode(devicecodes.NormalizeUserCode(code)),
	})
}

const activateGenericError = "Code is invalid or expired."

const (
	approveDecision = "approve"
	denyDecision    = "deny"
)

// maxTokenNameLen bounds the user-supplied token label.
const maxTokenNameLen = 64

func (h *handlers) activateSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	step := r.FormValue("step")
	userCode := devicecodes.NormalizeUserCode(r.FormValue("user_code"))

	switch step {
	case "lookup":
		h.activateLookup(w, r, userCode)
	case "decide":
		h.activateDecide(w, r, userCode)
	default:
		http.Error(w, "invalid step", http.StatusBadRequest)
	}
}

func (h *handlers) activateLookup(w http.ResponseWriter, r *http.Request, userCode string) {
	if userCode == "" {
		h.render(w, r, "activate.html", pageData{
			Title:    "Activate device",
			Error:    activateGenericError,
			UserCode: "",
		})

		return
	}

	if !h.userCodeLockout.Allow(userCode) {
		w.WriteHeader(http.StatusTooManyRequests)
		h.render(w, r, "activate.html", pageData{
			Title:    "Activate device",
			Error:    "Too many attempts. Try again in an hour.",
			UserCode: devicecodes.FormatUserCode(userCode),
		})

		return
	}

	row, err := devicecodes.LookupByUserCode(r.Context(), userCode)
	if err != nil {
		h.userCodeLockout.RecordFailure(userCode)

		slog.WarnContext(
			r.Context(), "activate lookup failed",
			"user_code", userCode,
			"error", err,
		)
		h.render(w, r, "activate.html", pageData{
			Title:    "Activate device",
			Error:    activateGenericError,
			UserCode: devicecodes.FormatUserCode(userCode),
		})

		return
	}

	h.userCodeLockout.RecordSuccess(userCode)
	h.activateConfirm(w, r, &row, userCode)
}

// activateConfirm renders the confirmation page for a looked-up device code, or
// an "already handled" notice when it has already been approved or denied.
func (h *handlers) activateConfirm(w http.ResponseWriter, r *http.Request, row *devicecodes.DeviceCode, userCode string) {
	if row.ApprovedAt != nil || row.DeniedAt != nil {
		// User_code already decided; nothing to confirm.
		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "This code has already been handled.",
		})

		return
	}

	clientName := clientNameOf(row)

	tokenName := clientName
	if tokenName == "" {
		tokenName = "cli"
	}

	h.render(w, r, "activate_confirm.html", pageData{
		Title:      "Confirm device",
		UserCode:   devicecodes.FormatUserCode(userCode),
		ClientName: clientName,
		TokenName:  tokenName,
	})
}

func (h *handlers) activateDecide(w http.ResponseWriter, r *http.Request, userCode string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	userID := userIDFromRequest(r)

	decision := r.FormValue("decision")
	tokenName := strings.TrimSpace(r.FormValue("token_name"))

	if userCode == "" || (decision != approveDecision && decision != denyDecision) {
		http.Error(w, "invalid request", http.StatusBadRequest)

		return
	}

	row, err := devicecodes.LookupByUserCode(r.Context(), userCode)
	if err != nil {
		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "This code is no longer valid.",
		})

		return
	}

	if row.ApprovedAt != nil || row.DeniedAt != nil {
		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "This code has already been handled.",
		})

		return
	}

	if decision == approveDecision {
		h.activateApprove(w, r, row.ID, userID, userCode, tokenName, clientNameOf(&row))

		return
	}

	h.activateDeny(w, r, row.ID, userID, userCode)
}

func clientNameOf(row *devicecodes.DeviceCode) string {
	if row.ClientName != nil {
		return *row.ClientName
	}

	return ""
}

func (h *handlers) activateApprove(
	w http.ResponseWriter, r *http.Request,
	id, userID uuid.UUID, userCode, tokenName, clientName string,
) {
	if tokenName == "" || len(tokenName) > maxTokenNameLen {
		h.render(w, r, "activate_confirm.html", pageData{
			Title:      "Confirm device",
			UserCode:   devicecodes.FormatUserCode(userCode),
			ClientName: clientName,
			TokenName:  tokenName,
			Error:      "Token name is required (max 64 chars).",
		})

		return
	}

	if approveErr := devicecodes.Approve(r.Context(), id, userID, tokenName); approveErr != nil {
		slog.WarnContext(
			r.Context(), "activate approve failed",
			"user_code", userCode,
			"error", approveErr,
		)
		h.render(w, r, "activate_done.html", pageData{
			Title: "Activate device",
			Error: "Could not approve this device — it may have just expired.",
		})

		return
	}

	slog.InfoContext(
		r.Context(), "device approved",
		"event", "device_approve",
		"user_code", userCode,
		"user_id", userID,
		"token_name", tokenName,
	)

	h.render(w, r, "activate_done.html", pageData{
		Title:  "Activate device",
		Banner: "Device approved. Return to your CLI — it should complete sign-in within a few seconds.",
	})
}

func (h *handlers) activateDeny(
	w http.ResponseWriter, r *http.Request, id, userID uuid.UUID, userCode string,
) {
	if denyErr := devicecodes.Deny(r.Context(), id); denyErr != nil {
		slog.WarnContext(
			r.Context(), "activate deny failed",
			"user_code", userCode,
			"error", denyErr,
		)
		h.render(w, r, "activate_done.html", pageData{
			Title: "Activate device",
			Error: "Could not deny this device — it may have just expired.",
		})

		return
	}

	slog.InfoContext(
		r.Context(), "device denied",
		"event", "device_deny",
		"user_code", userCode,
		"user_id", userID,
	)

	h.render(w, r, "activate_done.html", pageData{
		Title:  "Activate device",
		Banner: "Device denied. The CLI will see access_denied on its next poll.",
	})
}
