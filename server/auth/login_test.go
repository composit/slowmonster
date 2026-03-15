package auth

import (
	"testing"
)

func TestSessionToken(t *testing.T) {
	// Test that Session struct properly holds token
	token := "test.jwt.token"
	session := Session{Token: token}
	
	if session.Token != token {
		t.Errorf("Expected token %s, got %s", token, session.Token)
	}
}

// Note: Login function tests require database mocking or integration testing
// as they depend on GetUserByUsername which queries the database