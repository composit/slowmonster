package web

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
)

type consentPage struct {
	ClientID      string
	ClientName    string
	RedirectURI   string
	State         string
	CodeChallenge string
	Scope         string
	Resource      string
	CSRFToken     string
	Scopes        []string
}

func (h *handlers) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	if q.Get("response_type") != "code" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_response_type", "only code is supported")

		return
	}

	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")
	codeChallenge := q.Get("code_challenge")
	codeChallengeMethod := q.Get("code_challenge_method")
	scope := q.Get("scope")
	state := q.Get("state")
	resource := q.Get("resource")

	if clientID == "" || redirectURI == "" || codeChallenge == "" || resource == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "missing required parameter")

		return
	}

	if codeChallengeMethod != "S256" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "code_challenge_method must be S256")

		return
	}

	client, err := oauth.LookupByID(r.Context(), clientID)
	if err != nil {
		if errors.Is(err, oauth.ErrClientNotFound) {
			writeOAuthError(w, http.StatusBadRequest, "invalid_client", "unknown client_id")

			return
		}

		slog.ErrorContext(r.Context(), "oauth authorize lookup client", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "lookup failed")

		return
	}

	if err := client.ValidateRedirectURI(redirectURI); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "redirect_uri not registered")

		return
	}

	if scope == "" {
		scope = client.Scope
	} else if !oauth.ScopeContains(client.Scope, scope) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_scope", "requested scope exceeds client registration")

		return
	}

	// userIDFromRequest is the existing helper in web/handlers.go that pulls
	// the authenticated user UUID off the context. requireAuth guarantees it's set.
	userID := userIDFromRequest(r)

	// Prior grant covering this scope?
	grant, err := oauth.LookupGrant(r.Context(), userID, clientID)
	switch {
	case err == nil && oauth.ScopeContains(grant.Scope, scope):
		h.issueCodeAndRedirect(w, r, oauth.AuthzCodeInput{
			ClientID:      clientID,
			UserID:        userID,
			RedirectURI:   redirectURI,
			CodeChallenge: codeChallenge,
			Scope:         scope,
			Resource:      resource,
		}, state)

		return
	case err != nil && !errors.Is(err, oauth.ErrGrantNotFound):
		slog.ErrorContext(r.Context(), "oauth authorize grant lookup", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "grant lookup failed")

		return
	}

	csrfToken := h.ensureCSRFTokenForReq(w, r)

	page := consentPage{
		ClientID:      clientID,
		ClientName:    client.Name,
		RedirectURI:   redirectURI,
		State:         state,
		CodeChallenge: codeChallenge,
		Scope:         scope,
		Scopes:        strings.Fields(scope),
		Resource:      resource,
		CSRFToken:     csrfToken,
	}

	if err := h.tmpl.ExecuteTemplate(w, "oauth_consent.html", page); err != nil {
		slog.ErrorContext(r.Context(), "oauth authorize render", "error", err)
		http.Error(w, "internal", http.StatusInternalServerError)
	}
}

func (h *handlers) oauthAuthorizeConsent(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "form parse")

		return
	}

	decision := r.FormValue("decision")
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	state := r.FormValue("state")
	codeChallenge := r.FormValue("code_challenge")
	scope := r.FormValue("scope")
	resource := r.FormValue("resource")

	client, err := oauth.LookupByID(r.Context(), clientID)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client", "unknown client_id")

		return
	}

	if vErr := client.ValidateRedirectURI(redirectURI); vErr != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "redirect_uri not registered")

		return
	}

	if !oauth.ScopeContains(client.Scope, scope) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_scope", "requested scope exceeds client registration")

		return
	}

	userID := userIDFromRequest(r)

	if decision != "allow" {
		redirect := redirectURI
		params := url.Values{}
		params.Set("error", "access_denied")

		if state != "" {
			params.Set("state", state)
		}

		redirect = appendQuery(redirect, params)
		http.Redirect(w, r, redirect, http.StatusFound)

		return
	}

	if err := oauth.RememberGrant(r.Context(), userID, clientID, scope); err != nil {
		slog.ErrorContext(r.Context(), "oauth authorize remember grant", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "grant save failed")

		return
	}

	h.issueCodeAndRedirect(w, r, oauth.AuthzCodeInput{
		ClientID:      clientID,
		UserID:        userID,
		RedirectURI:   redirectURI,
		CodeChallenge: codeChallenge,
		Scope:         scope,
		Resource:      resource,
	}, state)
}

func (h *handlers) issueCodeAndRedirect(w http.ResponseWriter, r *http.Request, in oauth.AuthzCodeInput, state string) {
	code, err := oauth.IssueAuthzCode(r.Context(), in)
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth issue authz code", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "code issue failed")

		return
	}

	params := url.Values{}
	params.Set("code", code)

	if state != "" {
		params.Set("state", state)
	}

	http.Redirect(w, r, appendQuery(in.RedirectURI, params), http.StatusFound)
}

func appendQuery(target string, params url.Values) string {
	if strings.Contains(target, "?") {
		return target + "&" + params.Encode()
	}

	return target + "?" + params.Encode()
}
