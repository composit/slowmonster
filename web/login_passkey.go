package web

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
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

func (h *handlers) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(waSessionCookie)
	if err != nil {
		http.Error(w, "missing session cookie", http.StatusBadRequest)
		return
	}

	entry, err := h.sessions.Take(cookie.Value)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn login session take failed", "error", err)
		http.Error(w, "session not found or expired", http.StatusBadRequest)

		return
	}

	// resolvedUserID captures the user resolved by the userHandle
	// callback so we know who to mint a session for after
	// FinishDiscoverableLogin returns.
	var resolvedUserID uuid.UUID

	// resolvedCredentialDBID is the internal/credentials row ID of the
	// asserted credential (NOT the WebAuthn credential_id bytes).
	var resolvedCredentialDBID uuid.UUID

	// storedSignCount is the value before this assertion; used to
	// detect counter regression when go-webauthn does not.
	var storedSignCount int64

	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		userID, parseErr := uuid.FromBytes(userHandle)
		if parseErr != nil {
			return nil, errors.New("invalid user handle")
		}

		cred, lookupErr := credentials.LookupByCredentialID(r.Context(), rawID)
		if lookupErr != nil {
			return nil, lookupErr
		}

		if cred.UserID != userID {
			return nil, credentials.ErrNotOwned
		}

		user, userErr := auth.GetUserByID(r.Context(), userID)
		if userErr != nil {
			return nil, userErr
		}

		creds, listErr := credentials.List(r.Context(), userID)
		if listErr != nil {
			return nil, listErr
		}

		resolvedUserID = userID
		resolvedCredentialDBID = cred.ID
		storedSignCount = cred.SignCount

		waUser := internalwa.NewUser(user.ID, user.Username, creds)

		return waUser, nil
	}

	cred, err := h.wa.FinishDiscoverableLogin(handler, *entry.Data, r)
	if err != nil {
		slog.WarnContext(r.Context(), "webauthn finish login", "error", err)
		http.Error(w, "sign-in verification failed", http.StatusUnauthorized)

		return
	}

	newCount := int64(cred.Authenticator.SignCount) //nolint:gosec // bounded by webauthn protocol

	if cred.Authenticator.CloneWarning || (newCount != 0 && newCount <= storedSignCount) {
		if markErr := credentials.MarkCloned(r.Context(), resolvedCredentialDBID); markErr != nil {
			slog.ErrorContext(r.Context(), "marking cloned", "credential_id", resolvedCredentialDBID, "error", markErr)
		}

		slog.ErrorContext(
			r.Context(), "passkey clone detected",
			"event", "passkey_clone",
			"user_id", resolvedUserID,
			"credential_id", resolvedCredentialDBID,
			"stored_sign_count", storedSignCount,
			"asserted_sign_count", newCount,
		)
		http.Error(w, "credential clone detected; use recovery code", http.StatusUnauthorized)

		return
	}

	if err := credentials.AdvanceSignCount(r.Context(), resolvedCredentialDBID, newCount); err != nil {
		h.serverError(w, "advancing sign_count", err)
		return
	}

	session, err := auth.MintSession(r.Context(), resolvedUserID, h.privateKeyFile)
	if err != nil {
		h.serverError(w, "minting session", err)
		return
	}

	h.setSessionCookie(w, session.Token)

	slog.InfoContext(
		r.Context(), "passkey sign-in",
		"event", "passkey_signin",
		"user_id", resolvedUserID,
		"credential_id", resolvedCredentialDBID,
	)

	redirect := safeNext(r.URL.Query().Get("next"))
	writeJSON(w, http.StatusOK, map[string]string{"redirect": redirect})
}
