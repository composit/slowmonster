package oauth

import (
	"encoding/json"
	"testing"
)

func TestAuthorizationServerMetadata_RequiredFields(t *testing.T) {
	t.Parallel()

	meta := BuildMetadata(MetadataInput{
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

	// Must advertise S256 only (MCP requires PKCE S256).
	methods, _ := parsed["code_challenge_methods_supported"].([]any)
	if len(methods) != 1 || methods[0] != "S256" {
		t.Errorf("code_challenge_methods_supported = %v, want [S256]", methods)
	}

	// Must advertise both authorization_code and refresh_token.
	grants, _ := parsed["grant_types_supported"].([]any)

	gset := map[string]bool{}
	for _, g := range grants {
		gset[g.(string)] = true
	}

	if !gset["authorization_code"] || !gset["refresh_token"] {
		t.Errorf("grant_types_supported missing required values: %v", grants)
	}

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
