package web

import (
	"net/http"
	"time"

	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

func (h *handlers) passkeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	options, sessionData, err := h.wa.BeginDiscoverableLogin()
	if err != nil {
		h.serverError(w, "begin discoverable login", err)
		return
	}

	sessID := h.sessions.Put(internalwa.Entry{
		Data: sessionData,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     waSessionCookie,
		Value:    sessID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   h.cookiesSecure,
		MaxAge:   int((5 * time.Minute).Seconds()),
	})

	writeJSON(w, http.StatusOK, options)
}
