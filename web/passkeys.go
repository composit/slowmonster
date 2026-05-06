package web

import (
	"log/slog"
	"net/http"

	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

func (h *handlers) passkeysPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading credentials", err)
		return
	}

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "loading recovery code count", "error", err)

		count = 0
	}

	h.render(w, r, "passkeys.html", pageData{
		Title:             "Passkeys",
		Credentials:       creds,
		RecoveryCodeCount: count,
	})
}
