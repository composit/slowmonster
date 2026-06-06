package client_test

import (
	"path/filepath"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

func TestNewSessionNormalizesAPIURLWithScheme(t *testing.T) {
	t.Parallel()

	tokenFile := filepath.Join(t.TempDir(), "token")

	session, err := client.NewSession("https://slowmo.sh", 50051, tokenFile, false)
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
