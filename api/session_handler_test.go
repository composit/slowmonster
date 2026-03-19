package api_test

import (
	"context"
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

var errInvalidCredentials = errors.New("invalid credentials")

type fakeAuth struct {
	err     error
	session auth.Session
}

func (f fakeAuth) Login(_ context.Context, _, _, _ string) (auth.Session, error) {
	return f.session, f.err
}

func TestSessionCreateSuccess(t *testing.T) {
	t.Parallel()

	const token = "test token"

	s := api.Server{
		Auth: fakeAuth{session: auth.Session{Token: token}},
	}

	resp, err := s.Create(context.Background(), &api.Login{})
	if err != nil {
		t.Fatal(err)
	}

	if resp.GetToken() != token {
		t.Errorf("unexpected token: %s is not %s", resp.GetToken(), token)
	}
}

func TestSessionCreateFailure(t *testing.T) {
	t.Parallel()

	s := api.Server{
		Auth: fakeAuth{err: errInvalidCredentials},
	}

	_, err := s.Create(context.Background(), &api.Login{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
