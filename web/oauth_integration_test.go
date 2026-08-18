//go:build integrationTest

package web_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"

	jwt "github.com/dgrijalva/jwt-go"
)

// integrationBaseURL is the dev server URL. Override with SLOWMOSRV_INTEGRATION_URL.
func integrationBaseURL() string {
	if v := os.Getenv("SLOWMOSRV_INTEGRATION_URL"); v != "" {
		return v
	}
	return "http://localhost:8080"
}

// devUserCreds returns username/password for an existing seeded dev user.
// Override with SLOWMOSRV_INTEGRATION_USER / SLOWMOSRV_INTEGRATION_PASS.
func devUserCreds() (string, string) {
	user := os.Getenv("SLOWMOSRV_INTEGRATION_USER")
	pass := os.Getenv("SLOWMOSRV_INTEGRATION_PASS")
	if user == "" {
		user = "dev"
	}
	if pass == "" {
		// The seeded dev user's password is "password" (see dev/seed.sql).
		pass = "password"
	}
	return user, pass
}

// csrfToken reads the double-submit CSRF cookie the server sets when it renders
// a form page (login, consent). Its value must be echoed back in the _csrf
// field of the matching POST, or csrfMiddleware rejects the request with 403.
func csrfToken(t *testing.T, jar http.CookieJar, base string) string {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse base url: %v", err)
	}
	for _, c := range jar.Cookies(u) {
		if c.Name == "csrf_token" {
			return c.Value
		}
	}
	t.Fatalf("no csrf_token cookie was set by %s", base)
	return ""
}

func TestOAuth_FullCodeFlow(t *testing.T) {
	base := integrationBaseURL()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	hc := &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 1. Log in as the dev user — populates the auth cookie on jar.
	// GET /login first so the server sets the CSRF cookie we echo back below.
	loginPage, err := hc.Get(base + "/login")
	if err != nil {
		t.Fatalf("GET /login: %v", err)
	}
	loginPage.Body.Close()
	user, pass := devUserCreds()
	loginForm := url.Values{"username": {user}, "password": {pass}, "_csrf": {csrfToken(t, jar, base)}}
	loginReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/login", strings.NewReader(loginForm.Encode()))
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginResp, err := hc.Do(loginReq)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	loginResp.Body.Close()
	// A successful loginSubmit sets the session cookie and 303-redirects; a 200
	// means the login form re-rendered because the credentials were rejected.
	if loginResp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status %d (want 303; 200 = bad credentials re-render)", loginResp.StatusCode)
	}

	// 2. Register a public OAuth client.
	regBody := `{
        "client_name": "integration-test",
        "redirect_uris": ["http://localhost:9999/cb"],
        "token_endpoint_auth_method": "none"
    }`
	regReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/oauth/register", strings.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/json")
	regResp, err := hc.Do(regReq)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	regBytes, _ := io.ReadAll(regResp.Body)
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register status %d body %s", regResp.StatusCode, string(regBytes))
	}

	var reg struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(regBytes, &reg); err != nil {
		t.Fatalf("register decode: %v body %s", err, string(regBytes))
	}

	// 3. PKCE verifier+challenge.
	verifier := "integration-test-verifier-x" + strings.Repeat("y", 60)
	chSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(chSum[:])

	// 4. GET /oauth/authorize -> consent page.
	authURL := base + "/oauth/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {reg.ClientID},
		"redirect_uri":          {"http://localhost:9999/cb"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"scope":                 {"slowmo.read slowmo.write"},
		"state":                 {"xyz"},
		"resource":              {"http://localhost:9999/"},
	}.Encode()

	authResp, err := hc.Get(authURL)
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	authResp.Body.Close()
	if authResp.StatusCode != http.StatusOK {
		t.Fatalf("authorize status %d", authResp.StatusCode)
	}

	// 5. Submit consent.
	consentForm := url.Values{
		"client_id":      {reg.ClientID},
		"redirect_uri":   {"http://localhost:9999/cb"},
		"state":          {"xyz"},
		"code_challenge": {challenge},
		"scope":          {"slowmo.read slowmo.write"},
		"resource":       {"http://localhost:9999/"},
		"decision":       {"allow"},
		// The GET /oauth/authorize above refreshed the CSRF cookie; echo it back.
		"_csrf": {csrfToken(t, jar, base)},
	}
	consentReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/oauth/authorize/consent", strings.NewReader(consentForm.Encode()))
	consentReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	consentResp, err := hc.Do(consentReq)
	if err != nil {
		t.Fatalf("consent: %v", err)
	}
	consentResp.Body.Close()
	if consentResp.StatusCode != http.StatusFound {
		t.Fatalf("consent status %d", consentResp.StatusCode)
	}

	loc, _ := consentResp.Location()
	if loc == nil {
		t.Fatalf("consent missing Location header")
	}
	code := loc.Query().Get("code")
	if code == "" {
		t.Fatalf("no code in redirect: %s", loc.String())
	}
	if loc.Query().Get("state") != "xyz" {
		t.Fatalf("state echo mismatch: %s", loc.Query().Get("state"))
	}

	// 6. POST /oauth/token with the code.
	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {reg.ClientID},
		"redirect_uri":  {"http://localhost:9999/cb"},
		"code_verifier": {verifier},
	}
	tokenReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/oauth/token", strings.NewReader(tokenForm.Encode()))
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenResp, err := hc.Do(tokenReq)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	tokenBytes, _ := io.ReadAll(tokenResp.Body)
	tokenResp.Body.Close()
	if tokenResp.StatusCode != http.StatusOK {
		t.Fatalf("token status %d body %s", tokenResp.StatusCode, string(tokenBytes))
	}

	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Scope        string `json:"scope"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(tokenBytes, &tok); err != nil {
		t.Fatalf("token decode: %v body %s", err, string(tokenBytes))
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" || tok.ExpiresIn <= 0 {
		t.Fatalf("incomplete token response: %+v", tok)
	}

	// 7. Verify the access token parses (no signature check; we trust the server).
	//    Use ParseUnverified so the test does not need to fetch JWKS here.
	parser := &jwt.Parser{}
	parsed, _, err := parser.ParseUnverified(tok.AccessToken, jwt.MapClaims{})
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("claims type %T", parsed.Claims)
	}
	for _, k := range []string{"iss", "sub", "aud", "scope", "user_id", "exp", "iat"} {
		if _, ok := claims[k]; !ok {
			t.Errorf("missing claim %q", k)
		}
	}
	if claims["aud"] != "http://localhost:9999/" {
		t.Errorf("aud = %v", claims["aud"])
	}

	// 8. Use the refresh token to rotate.
	refreshForm := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tok.RefreshToken},
		"client_id":     {reg.ClientID},
	}
	refReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/oauth/token", strings.NewReader(refreshForm.Encode()))
	refReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	refResp, err := hc.Do(refReq)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	refBytes, _ := io.ReadAll(refResp.Body)
	refResp.Body.Close()
	if refResp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status %d body %s", refResp.StatusCode, string(refBytes))
	}

	var refTok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(refBytes, &refTok); err != nil {
		t.Fatalf("refresh decode: %v", err)
	}
	if refTok.AccessToken == "" || refTok.RefreshToken == "" {
		t.Fatalf("incomplete refresh response: %+v", refTok)
	}
	if refTok.RefreshToken == tok.RefreshToken {
		t.Fatalf("refresh token was not rotated")
	}

	// 9. The original refresh token must now be invalid.
	replayForm := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tok.RefreshToken},
		"client_id":     {reg.ClientID},
	}
	replayReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/oauth/token", strings.NewReader(replayForm.Encode()))
	replayReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	replayResp, err := hc.Do(replayReq)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	replayBytes, _ := io.ReadAll(replayResp.Body)
	replayResp.Body.Close()
	if replayResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("replay expected 400, got %d body %s", replayResp.StatusCode, string(replayBytes))
	}

	// Sanity: don't leak fmt unused import on older Go.
	_ = fmt.Sprintf
}
