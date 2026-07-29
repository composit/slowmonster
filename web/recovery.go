package web

import (
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

// recoveryCodesSetup renders newly-generated codes the first time a
// user enrolls a passkey. Generates fresh codes only if the user has
// none; otherwise redirects to the status page.
func (h *handlers) recoveryCodesSetup(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "checking recovery codes", err)

		return
	}

	if count > 0 {
		http.Redirect(w, r, "/recovery-codes", http.StatusSeeOther)

		return
	}

	codes, err := recovery.Persist(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "generating recovery codes", err)

		return
	}

	h.render(w, r, "recovery_codes_setup.html", pageData{
		Title:         "Recovery codes",
		RecoveryCodes: codes,
	})
}

// recoveryCodesStatus renders the count + regenerate button.
func (h *handlers) recoveryCodesStatus(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading recovery code count", err)

		return
	}

	h.render(w, r, "recovery_codes.html", pageData{
		Title:             "Recovery codes",
		RecoveryCodeCount: count,
	})
}

// recoveryCodesRegenerate generates a fresh batch and shows them once.
func (h *handlers) recoveryCodesRegenerate(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	codes, err := recovery.Persist(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "regenerating recovery codes", err)

		return
	}

	h.render(w, r, "recovery_codes_setup.html", pageData{
		Title:         "Recovery codes",
		RecoveryCodes: codes,
	})
}
