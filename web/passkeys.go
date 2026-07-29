package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

func (h *handlers) passkeysPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading credentials", err)

		return
	}

	count, err := recovery.CountUnused(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "loading recovery code count", "error", err)

		count = 0
	}

	banner := ""
	if r.URL.Query().Get("banner") == "recovery" {
		banner = "Recovery code used. Review your passkeys and enroll a new one if needed."
	}

	h.render(w, r, "passkeys.html", pageData{
		Title:             "Passkeys",
		Credentials:       creds,
		RecoveryCodeCount: count,
		Banner:            banner,
	})
}

const waSessionCookie = "wa_session"

// waSessionTTL bounds how long a pending WebAuthn ceremony session is valid.
const waSessionTTL = 5 * time.Minute

func writeJSON(ctx context.Context, w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.WarnContext(ctx, "encoding json response", "error", err)
	}
}

// buildExclusions converts stored credentials into WebAuthn exclusion
// descriptors so already-registered authenticators are not re-enrolled.
func buildExclusions(creds []credentials.Credential) []protocol.CredentialDescriptor {
	exclusions := make([]protocol.CredentialDescriptor, 0, len(creds))

	for i := range creds {
		c := &creds[i]

		transports := make([]protocol.AuthenticatorTransport, 0, len(c.Transports))
		for _, t := range c.Transports {
			transports = append(transports, protocol.AuthenticatorTransport(t))
		}

		exclusions = append(exclusions, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: protocol.URLEncodedBase64(c.CredentialID),
			Transport:    transports,
		})
	}

	return exclusions
}

type registerBeginRequest struct {
	Name string `json:"name"`
}

// decodeRegisterName decodes and validates the credential name from the
// registration request body. ok is false when an error response was written.
func decodeRegisterName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body registerBeginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)

		return "", false
	}

	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > maxTokenNameLen {
		http.Error(w, "name required (max 64 chars)", http.StatusBadRequest)

		return "", false
	}

	return name, true
}

func (h *handlers) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	name, ok := decodeRegisterName(w, r)
	if !ok {
		return
	}

	user, err := auth.GetUserByID(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading user", err)

		return
	}

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading credentials", err)

		return
	}

	waUser := internalwa.NewUser(user.ID, user.Username, creds)

	exclusions := buildExclusions(creds)

	options, sessionData, err := h.wa.BeginRegistration(
		waUser,
		webauthn.WithExclusions(exclusions),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}),
	)
	if err != nil {
		h.serverError(r.Context(), w, "begin registration", err)

		return
	}

	sessID := h.sessions.Put(internalwa.Entry{
		UserID: userID,
		Name:   name,
		Data:   sessionData,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     waSessionCookie,
		Value:    sessID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   h.cookiesSecure,
		MaxAge:   int(waSessionTTL.Seconds()),
	})

	writeJSON(r.Context(), w, options)
}

func (h *handlers) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	cookie, err := r.Cookie(waSessionCookie)
	if err != nil {
		http.Error(w, "missing session cookie", http.StatusBadRequest)

		return
	}

	entry, err := h.sessions.Take(cookie.Value)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn session take failed", "error", err)
		http.Error(w, "session not found or expired", http.StatusBadRequest)

		return
	}

	if entry.UserID != userID {
		http.Error(w, "session does not match user", http.StatusForbidden)

		return
	}

	user, err := auth.GetUserByID(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading user", err)

		return
	}

	creds, err := credentials.List(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading credentials", err)

		return
	}

	waUser := internalwa.NewUser(user.ID, user.Username, creds)

	cred, err := h.wa.FinishRegistration(waUser, *entry.Data, r)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn finish registration", "error", err)
		http.Error(w, "registration verification failed", http.StatusBadRequest)

		return
	}

	if _, err := credentials.Insert(r.Context(), userID, entry.Name, cred); err != nil {
		h.serverError(r.Context(), w, "persisting credential", err)

		return
	}

	// First-credential? Redirect to recovery-codes/setup; else to /passkeys.
	redirect := "/passkeys"
	if len(creds) == 0 {
		redirect = "/recovery-codes/setup"
	}

	writeJSON(r.Context(), w, map[string]string{"redirect": redirect})
}

func (h *handlers) passkeyDelete(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	idStr := r.PathValue("id")

	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, "invalid credential id", http.StatusBadRequest)

		return
	}

	if err := credentials.DeleteByID(r.Context(), userID, id); err != nil {
		if errors.Is(err, credentials.ErrNotOwned) {
			http.Error(w, "not your credential", http.StatusForbidden)

			return
		}

		h.serverError(r.Context(), w, "deleting credential", err)

		return
	}

	http.Redirect(w, r, "/passkeys", http.StatusSeeOther)
}
