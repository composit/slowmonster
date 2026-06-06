package oauth_test

import (
	"encoding/json"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
)

func TestAuthorizationServerMetadata_RequiredFields(t *testing.T) {
	t.Parallel()

	meta := oauth.BuildMetadata(oauth.MetadataInput{
		Issuer:          "https://slowmonster.test/",
		BaseURL:         "https://slowmonster.test",
		ScopesSupported: []string{"slowmo.read", "slowmo.write"},
	})

	body, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	checkRequiredFields(t, parsed)
	checkChallengeMethods(t, parsed)
	checkGrantTypes(t, parsed)
	checkEndpoints(t, parsed)
}

func checkRequiredFields(t *testing.T, parsed map[string]any) {
	t.Helper()

	required := []string{
		"issuer", "authorization_endpoint", "token_endpoint",
		"jwks_uri", "registration_endpoint",
		"response_types_supported", "grant_types_supported",
		"code_challenge_methods_supported", "scopes_supported",
		"token_endpoint_auth_methods_supported",
	}
	for _, k := range required {
		if _, ok := parsed[k]; !ok {
			t.Errorf("missing required field %q", k)
		}
	}
}

func checkChallengeMethods(t *testing.T, parsed map[string]any) {
	t.Helper()

	// Must advertise S256 only (MCP requires PKCE S256).
	methods, ok := parsed["code_challenge_methods_supported"].([]any)
	if !ok || len(methods) != 1 || methods[0] != "S256" {
		t.Errorf("code_challenge_methods_supported = %v, want [S256]", parsed["code_challenge_methods_supported"])
	}
}

func checkGrantTypes(t *testing.T, parsed map[string]any) {
	t.Helper()

	// Must advertise both authorization_code and refresh_token.
	grants, ok := parsed["grant_types_supported"].([]any)
	if !ok {
		t.Fatalf("grant_types_supported missing or wrong type: %v", parsed["grant_types_supported"])
	}

	gset := map[string]bool{}

	for _, g := range grants {
		s, isStr := g.(string)
		if isStr {
			gset[s] = true
		}
	}

	if !gset["authorization_code"] || !gset["refresh_token"] {
		t.Errorf("grant_types_supported missing required values: %v", grants)
	}
}

func checkEndpoints(t *testing.T, parsed map[string]any) {
	t.Helper()

	if parsed["issuer"] != "https://slowmonster.test/" {
		t.Errorf("issuer = %v", parsed["issuer"])
	}

	if parsed["authorization_endpoint"] != "https://slowmonster.test/oauth/authorize" {
		t.Errorf("authorization_endpoint = %v", parsed["authorization_endpoint"])
	}

	if parsed["token_endpoint"] != "https://slowmonster.test/oauth/token" {
		t.Errorf("token_endpoint = %v", parsed["token_endpoint"])
	}

	if parsed["jwks_uri"] != "https://slowmonster.test/oauth/jwks" {
		t.Errorf("jwks_uri = %v", parsed["jwks_uri"])
	}
}
