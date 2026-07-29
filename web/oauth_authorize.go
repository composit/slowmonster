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

// authorizeParams holds the validated query parameters of an /oauth/authorize
// request.
type authorizeParams struct {
	clientID      string
	redirectURI   string
	codeChallenge string
	scope         string
	state         string
	resource      string
}

func (h *handlers) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	params, ok := parseAuthorizeQuery(w, r)
	if !ok {
		return
	}

	client, ok := h.resolveAuthorizeClient(w, r, &params)
	if !ok {
		return
	}

	// userIDFromRequest pulls the authenticated user UUID off the context;
	// requireAuth guarantees it's set.
	userID := userIDFromRequest(r)

	// Prior grant covering this scope?
	grant, err := oauth.LookupGrant(r.Context(), userID, params.clientID)
	switch {
	case err == nil && oauth.ScopeContains(grant.Scope, params.scope):
		h.issueCodeAndRedirect(w, r, &oauth.AuthzCodeInput{
			ClientID:      params.clientID,
			UserID:        userID,
			RedirectURI:   params.redirectURI,
			CodeChallenge: params.codeChallenge,
			Scope:         params.scope,
			Resource:      params.resource,
		}, params.state)

		return
	case err != nil && !errors.Is(err, oauth.ErrGrantNotFound):
		slog.ErrorContext(r.Context(), "oauth authorize grant lookup", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "grant lookup failed")

		return
	}

	h.renderConsent(w, r, &params, client.Name)
}

// parseAuthorizeQuery extracts and validates the authorize query parameters.
// ok is false when an error response has already been written.
func parseAuthorizeQuery(w http.ResponseWriter, r *http.Request) (authorizeParams, bool) {
	q := r.URL.Query()

	if q.Get("response_type") != "code" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "unsupported_response_type", "only code is supported")

		return authorizeParams{}, false
	}

	params := authorizeParams{
		clientID:      q.Get("client_id"),
		redirectURI:   q.Get("redirect_uri"),
		codeChallenge: q.Get("code_challenge"),
		scope:         q.Get("scope"),
		state:         q.Get("state"),
		resource:      q.Get("resource"),
	}

	if params.clientID == "" || params.redirectURI == "" || params.codeChallenge == "" || params.resource == "" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "missing required parameter")

		return authorizeParams{}, false
	}

	if q.Get("code_challenge_method") != "S256" {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "code_challenge_method must be S256")

		return authorizeParams{}, false
	}

	return params, true
}

// resolveAuthorizeClient looks up the client, validates the redirect URI, and
// resolves the effective scope (defaulting to the client's registered scope).
// ok is false when an error response has already been written.
func (h *handlers) resolveAuthorizeClient(
	w http.ResponseWriter, r *http.Request, params *authorizeParams,
) (oauth.Client, bool) {
	client, err := oauth.LookupByID(r.Context(), params.clientID)
	if err != nil {
		if errors.Is(err, oauth.ErrClientNotFound) {
			writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_client", "unknown client_id")

			return client, false
		}

		slog.ErrorContext(r.Context(), "oauth authorize lookup client", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "lookup failed")

		return client, false
	}

	if vErr := client.ValidateRedirectURI(params.redirectURI); vErr != nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "redirect_uri not registered")

		return client, false
	}

	if params.scope == "" {
		params.scope = client.Scope
	} else if !oauth.ScopeContains(client.Scope, params.scope) {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_scope", "requested scope exceeds client registration")

		return client, false
	}

	return client, true
}

// renderConsent renders the consent page for the authorize request.
func (h *handlers) renderConsent(w http.ResponseWriter, r *http.Request, params *authorizeParams, clientName string) {
	csrfToken := h.ensureCSRFTokenForReq(w, r)

	page := consentPage{
		ClientID:      params.clientID,
		ClientName:    clientName,
		RedirectURI:   params.redirectURI,
		State:         params.state,
		CodeChallenge: params.codeChallenge,
		Scope:         params.scope,
		Scopes:        strings.Fields(params.scope),
		Resource:      params.resource,
		CSRFToken:     csrfToken,
	}

	if err := h.tmpl.ExecuteTemplate(w, "oauth_consent.html", page); err != nil {
		slog.ErrorContext(r.Context(), "oauth authorize render", "error", err)
		http.Error(w, "internal", http.StatusInternalServerError)
	}
}

func (h *handlers) oauthAuthorizeConsent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	if err := r.ParseForm(); err != nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "form parse")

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
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_client", "unknown client_id")

		return
	}

	if vErr := client.ValidateRedirectURI(redirectURI); vErr != nil {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_request", "redirect_uri not registered")

		return
	}

	if !oauth.ScopeContains(client.Scope, scope) {
		writeOAuthError(r.Context(), w, http.StatusBadRequest, "invalid_scope", "requested scope exceeds client registration")

		return
	}

	userID := userIDFromRequest(r)

	if decision != "allow" {
		denyConsent(w, r, redirectURI, state)

		return
	}

	if err := oauth.RememberGrant(r.Context(), userID, clientID, scope); err != nil {
		slog.ErrorContext(r.Context(), "oauth authorize remember grant", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "grant save failed")

		return
	}

	h.issueCodeAndRedirect(w, r, &oauth.AuthzCodeInput{
		ClientID:      clientID,
		UserID:        userID,
		RedirectURI:   redirectURI,
		CodeChallenge: codeChallenge,
		Scope:         scope,
		Resource:      resource,
	}, state)
}

// denyConsent redirects back to the client with an access_denied error.
func denyConsent(w http.ResponseWriter, r *http.Request, redirectURI, state string) {
	params := url.Values{}
	params.Set("error", "access_denied")

	if state != "" {
		params.Set("state", state)
	}

	http.Redirect(w, r, appendQuery(redirectURI, params), http.StatusFound)
}

func (h *handlers) issueCodeAndRedirect(w http.ResponseWriter, r *http.Request, in *oauth.AuthzCodeInput, state string) {
	code, err := oauth.IssueAuthzCode(r.Context(), *in)
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth issue authz code", "error", err)
		writeOAuthError(r.Context(), w, http.StatusInternalServerError, "server_error", "code issue failed")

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
