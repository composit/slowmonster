package oauth

import "strings"

// AuthorizationServerMetadata mirrors RFC 8414 §2. JSON field order
// follows the spec's listing for readability of the served document.
type AuthorizationServerMetadata struct {
	Issuer                            string   `json:"issuer"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	JWKSURI                           string   `json:"jwks_uri"`
	RegistrationEndpoint              string   `json:"registration_endpoint"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
	ScopesSupported                   []string `json:"scopes_supported"`
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
}

// MetadataInput holds the variable inputs to BuildMetadata.
type MetadataInput struct {
	Issuer          string
	BaseURL         string
	ScopesSupported []string
}

// BuildMetadata returns an AS metadata document. BaseURL is used for the
// endpoint URLs; trailing slashes are trimmed. Issuer is preserved verbatim.
func BuildMetadata(in MetadataInput) AuthorizationServerMetadata {
	base := strings.TrimRight(in.BaseURL, "/")

	return AuthorizationServerMetadata{
		Issuer:                            in.Issuer,
		AuthorizationEndpoint:             base + "/oauth/authorize",
		TokenEndpoint:                     base + "/oauth/token",
		JWKSURI:                           base + "/oauth/jwks",
		RegistrationEndpoint:              base + "/oauth/register",
		ResponseTypesSupported:            []string{"code"},
		GrantTypesSupported:               []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported:     []string{"S256"},
		ScopesSupported:                   in.ScopesSupported,
		TokenEndpointAuthMethodsSupported: []string{"none", "client_secret_basic", "client_secret_post"},
	}
}

// Issuer bundles the per-server static OAuth settings the web handlers need.
type Issuer struct {
	URL             string
	BaseURL         string
	ScopesSupported []string
}
