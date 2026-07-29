package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

func (h *handlers) passkeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	options, sessionData, err := h.wa.BeginDiscoverableLogin()
	if err != nil {
		h.serverError(r.Context(), w, "begin discoverable login", err)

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
		MaxAge:   int(waSessionTTL.Seconds()),
	})

	writeJSON(r.Context(), w, options)
}

// loginResolution captures the user resolved by the discoverable-login
// userHandle callback so the caller knows who to mint a session for after
// FinishDiscoverableLogin returns.
type loginResolution struct {
	userID uuid.UUID
	// credentialDBID is the internal/credentials row ID of the asserted
	// credential (NOT the WebAuthn credential_id bytes).
	credentialDBID uuid.UUID
	// signCount is the value before this assertion; used to detect counter
	// regression when go-webauthn does not.
	signCount int64
}

func (h *handlers) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	cookie, err := r.Cookie(waSessionCookie)
	if err != nil {
		http.Error(w, "missing session cookie", http.StatusBadRequest)

		return
	}

	entry, err := h.sessions.Take(cookie.Value)
	if err != nil {
		slog.WarnContext(ctx, "webauthn login session take failed", "error", err)
		http.Error(w, "session not found or expired", http.StatusBadRequest)

		return
	}

	var res loginResolution

	cred, err := h.wa.FinishDiscoverableLogin(discoverableLoginHandler(ctx, &res), *entry.Data, r)
	if err != nil {
		slog.WarnContext(ctx, "webauthn finish login", "error", err)
		http.Error(w, "sign-in verification failed", http.StatusUnauthorized)

		return
	}

	newCount := int64(cred.Authenticator.SignCount)

	if cred.Authenticator.CloneWarning || (newCount != 0 && newCount <= res.signCount) {
		h.handleCloneDetected(ctx, w, &res, newCount)

		return
	}

	if advErr := credentials.AdvanceSignCount(ctx, res.credentialDBID, newCount); advErr != nil {
		h.serverError(r.Context(), w, "advancing sign_count", advErr)

		return
	}

	session, err := auth.MintSession(ctx, res.userID, h.privateKeyFile)
	if err != nil {
		h.serverError(r.Context(), w, "minting session", err)

		return
	}

	h.setSessionCookie(w, session.Token)

	slog.InfoContext(
		ctx, "passkey sign-in",
		"event", "passkey_signin",
		"user_id", res.userID,
		"credential_id", res.credentialDBID,
	)

	redirect := safeNext(r.URL.Query().Get("next"))
	writeJSON(r.Context(), w, map[string]string{"redirect": redirect})
}

// discoverableLoginHandler returns the WebAuthn userHandle resolver, recording
// the resolved identity into res for the caller.
func discoverableLoginHandler(
	ctx context.Context, res *loginResolution,
) func(rawID, userHandle []byte) (webauthn.User, error) {
	return func(rawID, userHandle []byte) (webauthn.User, error) {
		userID, parseErr := uuid.FromBytes(userHandle)
		if parseErr != nil {
			return nil, errors.New("invalid user handle") //nolint:err113 // simple validation error
		}

		cred, lookupErr := credentials.LookupByCredentialID(ctx, rawID)
		if lookupErr != nil {
			return nil, fmt.Errorf("looking up credential: %w", lookupErr)
		}

		if cred.UserID != userID {
			return nil, credentials.ErrNotOwned
		}

		user, userErr := auth.GetUserByID(ctx, userID)
		if userErr != nil {
			return nil, fmt.Errorf("loading user: %w", userErr)
		}

		creds, listErr := credentials.List(ctx, userID)
		if listErr != nil {
			return nil, fmt.Errorf("listing credentials: %w", listErr)
		}

		res.userID = userID
		res.credentialDBID = cred.ID
		res.signCount = cred.SignCount

		return internalwa.NewUser(user.ID, user.Username, creds), nil
	}
}

// handleCloneDetected marks the asserted credential as cloned, logs the event,
// and writes an error response instructing the user to use a recovery code.
func (h *handlers) handleCloneDetected(
	ctx context.Context, w http.ResponseWriter, res *loginResolution, assertedCount int64,
) {
	if markErr := credentials.MarkCloned(ctx, res.credentialDBID); markErr != nil {
		slog.ErrorContext(ctx, "marking cloned", "credential_id", res.credentialDBID, "error", markErr)
	}

	slog.ErrorContext(
		ctx, "passkey clone detected",
		"event", "passkey_clone",
		"user_id", res.userID,
		"credential_id", res.credentialDBID,
		"stored_sign_count", res.signCount,
		"asserted_sign_count", assertedCount,
	)
	http.Error(w, "credential clone detected; use recovery code", http.StatusUnauthorized)
}
