package client

import (
	"path/filepath"
	"testing"
)

func TestNewSessionNormalizesAPIURLWithScheme(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")

	session, err := NewSession("https://slowmo.sh", 50051, tokenFile, false)
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}

	t.Cleanup(func() {
		if errClose := session.CloseConn(); errClose != nil {
			t.Errorf("CloseConn() error = %v", errClose)
		}
	})

	if got := session.Conn.Target(); got != "slowmo.sh:50051" {
		t.Errorf("target = %q, want %q", got, "slowmo.sh:50051")
	}
}
