package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
)

const (
	csrfCookieName = "csrf_token"
	csrfHeaderName = "X-Csrf-Token"
	csrfFormField  = "_csrf"
	csrfTokenBytes = 32
)

// ensureCSRFTokenForReq returns the CSRF token for this request,
// generating and setting a new one if no cookie is present. The cookie
// is *not* HttpOnly so its value can be read by client JS for the
// X-CSRF-Token header.
func (h *handlers) ensureCSRFTokenForReq(w http.ResponseWriter, r *http.Request) string {
	return ensureCSRFTokenWithCookie(w, r, h.cookiesSecure)
}

// ensureCSRFToken is a test-friendly entry point that does not require
// a *handlers receiver. Production code should call ensureCSRFTokenForReq.
func ensureCSRFToken(w http.ResponseWriter, r *http.Request) string {
	return ensureCSRFTokenWithCookie(w, r, false)
}

func ensureCSRFTokenWithCookie(w http.ResponseWriter, r *http.Request, secure bool) string {
	if c, err := r.Cookie(csrfCookieName); err == nil && c.Value != "" {
		return c.Value
	}

	buf := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		// rand.Read failure on Linux is effectively unrecoverable; panic
		// matches stdlib precedent in similar paths.
		panic(err)
	}

	tok := base64.RawURLEncoding.EncodeToString(buf)

	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
	})

	return tok
}

// verifyCSRF returns true if the request's CSRF token (from header or
// form field) matches the cookie value. Constant-time comparison.
func verifyCSRF(r *http.Request) bool {
	c, err := r.Cookie(csrfCookieName)
	if err != nil || c.Value == "" {
		return false
	}

	supplied := r.Header.Get(csrfHeaderName)
	if supplied == "" {
		// FormValue parses form-encoded bodies. JSON POSTs MUST use the header.
		supplied = r.FormValue(csrfFormField)
	}

	if supplied == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(supplied)) == 1
}

// csrfMiddleware verifies CSRF tokens on mutating methods. Safe methods
// (GET/HEAD/OPTIONS) pass through. The middleware does NOT mint tokens —
// handlers that render templates are responsible for calling
// ensureCSRFTokenForReq before rendering.
func csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)

			return
		}

		// Programmatic OAuth endpoints are CSRF-exempt — clients are not browsers.
		// /oauth/authorize/consent IS a browser form and MUST require a CSRF token.
		switch r.URL.Path {
		case "/oauth/token", "/oauth/device/code", "/oauth/register":
			next.ServeHTTP(w, r)

			return
		}

		if !verifyCSRF(r) {
			http.Error(w, "CSRF token invalid or missing", http.StatusForbidden)

			return
		}

		next.ServeHTTP(w, r)
	})
}
