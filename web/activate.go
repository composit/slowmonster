package web

import (
	"log/slog"
	"net/http"
	"strings"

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

func (h *handlers) activateSubmit(w http.ResponseWriter, r *http.Request) {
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

	if row.ApprovedAt != nil || row.DeniedAt != nil {
		// User_code already decided; nothing to confirm.
		h.userCodeLockout.RecordSuccess(userCode)
		h.render(w, r, "activate_done.html", pageData{
			Title:  "Activate device",
			Banner: "This code has already been handled.",
		})

		return
	}

	clientName := ""
	if row.ClientName != nil {
		clientName = *row.ClientName
	}

	tokenName := clientName
	if tokenName == "" {
		tokenName = "cli"
	}

	h.userCodeLockout.RecordSuccess(userCode)
	h.render(w, r, "activate_confirm.html", pageData{
		Title:      "Confirm device",
		UserCode:   devicecodes.FormatUserCode(userCode),
		ClientName: clientName,
		TokenName:  tokenName,
	})
}

func (h *handlers) activateDecide(w http.ResponseWriter, r *http.Request, userCode string) {
	userID := userIDFromRequest(r)

	decision := r.FormValue("decision")
	tokenName := strings.TrimSpace(r.FormValue("token_name"))

	if userCode == "" || (decision != "approve" && decision != "deny") {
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

	clientName := ""
	if row.ClientName != nil {
		clientName = *row.ClientName
	}

	if decision == "approve" && (tokenName == "" || len(tokenName) > 64) {
		h.render(w, r, "activate_confirm.html", pageData{
			Title:      "Confirm device",
			UserCode:   devicecodes.FormatUserCode(userCode),
			ClientName: clientName,
			TokenName:  tokenName,
			Error:      "Token name is required (max 64 chars).",
		})

		return
	}

	switch decision {
	case "approve":
		if approveErr := devicecodes.Approve(r.Context(), row.ID, userID, tokenName); approveErr != nil {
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

	case "deny":
		if denyErr := devicecodes.Deny(r.Context(), row.ID); denyErr != nil {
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
}
