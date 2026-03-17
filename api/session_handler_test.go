package api_test

import (
	"context"
	"fmt"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

type fakeAuth struct {
	session auth.Session
	err     error
}

func (f fakeAuth) Login(_, _, _ string) (auth.Session, error) {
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

	if resp.Token != token {
		t.Errorf("unexpected token: %s is not %s", resp.Token, token)
	}
}

func TestSessionCreateFailure(t *testing.T) {
	t.Parallel()

	s := api.Server{
		Auth: fakeAuth{err: fmt.Errorf("invalid credentials")},
	}

	_, err := s.Create(context.Background(), &api.Login{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
