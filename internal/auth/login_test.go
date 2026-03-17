package auth //nolint:testpackage // tests need access to unexported Session struct fields

import (
	"testing"
)

func TestSessionToken(t *testing.T) {
	t.Parallel()

	// Test that Session struct properly holds token
	sessionToken := "test.jwt.token" //nolint:gosec // test value, not a real credential
	session := Session{Token: sessionToken}

	if session.Token != sessionToken {
		t.Errorf("Expected token %s, got %s", sessionToken, session.Token)
	}
}

// Note: Login function tests require database mocking or integration testing
// as they depend on GetUserByUsername which queries the database.
