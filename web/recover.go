package web

import (
	"errors"
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

func (h *handlers) recoverPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "recover.html", pageData{Title: "Recover account"})
}

const recoverGenericError = "Invalid recovery code or username."

func (h *handlers) recoverSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	username := r.FormValue("username")
	code := r.FormValue("code")

	if username == "" || code == "" {
		h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: recoverGenericError})

		return
	}

	if !h.recoveryLimiter.Allow(username) {
		slog.WarnContext(r.Context(), "recovery rate limit hit", "username", username)
		w.WriteHeader(http.StatusTooManyRequests)
		h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: "Too many attempts. Try again in an hour."})

		return
	}

	user, err := auth.GetUserByUsername(r.Context(), username)
	if err != nil {
		h.recoveryLimiter.RecordFailure(username)
		h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: recoverGenericError})

		return
	}

	if redeemErr := recovery.Redeem(r.Context(), user.ID, code); redeemErr != nil {
		h.recoveryLimiter.RecordFailure(username)

		if errors.Is(redeemErr, recovery.ErrCodeNotFound) {
			h.render(w, r, "recover.html", pageData{Title: "Recover account", Error: recoverGenericError})

			return
		}

		h.serverError(r.Context(), w, "redeeming recovery code", redeemErr)

		return
	}

	h.recoveryLimiter.RecordSuccess(username)

	session, err := auth.MintSession(r.Context(), user.ID, h.privateKeyFile)
	if err != nil {
		h.serverError(r.Context(), w, "minting session after recovery", err)

		return
	}

	h.setSessionCookie(w, session.Token)

	slog.InfoContext(
		r.Context(), "recovery code redeemed",
		"event", "recovery_redeem",
		"user_id", user.ID,
	)

	http.Redirect(w, r, "/passkeys?banner=recovery", http.StatusSeeOther)
}
