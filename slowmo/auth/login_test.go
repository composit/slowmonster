package auth_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

const testTokenFile = "/tmp/.test-slowmo-token" //nolint:gosec // test credential path

var errBadLogin = errors.New("bad login")

func TestLoginSuccessfully(t *testing.T) {
	t.Parallel()

	token := "some-old-token"
	c := &TestSessionClient{
		Session: &api.Session{
			Token: token,
		},
		TokenFile: testTokenFile,
	}

	u := testhelper.NewReturner()

	if err := auth.Login(t.Context(), c, u, "this", "that"); err != nil {
		t.Error(err)
	}

	tb, err := os.ReadFile(c.TokenFile)
	if err != nil {
		t.Error(err)
	}

	if tbs, expected := string(tb), token; tbs != expected {
		t.Errorf("unexpected token: '%s' is not equal to '%s'", tbs, expected)
	}
}

func TestBadUsername(t *testing.T) {
	t.Parallel()

	c := &TestSessionClient{
		Error: errBadLogin,
	}

	u := testhelper.NewReturner()

	if err := auth.Login(t.Context(), c, u, "incorrect", "one"); err == nil {
		t.Error("bad login should produce an error")
	}
}

// TestSessionClient is a test double for client.SessionClient.
type TestSessionClient struct {
	Session   *api.Session
	Error     error
	TokenFile string
}

// Login implements client.SessionClient.
func (s *TestSessionClient) Login(_ context.Context, _ *api.Login) (*api.Session, error) {
	return s.Session, s.Error
}

// GetTokenFile implements client.SessionClient.
func (s *TestSessionClient) GetTokenFile() string {
	return s.TokenFile
}
