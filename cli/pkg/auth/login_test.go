package auth_test

import (
	"fmt"
	"io/ioutil"
	"testing"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/auth"
)

const testTokenFile = "/tmp/.test-slowmo-token"

func TestLoginSuccessfully(t *testing.T) {
	c := &TestSessionClient{
		Session: &api.Session{
			Token: "test token",
		},
	}

	if err := auth.Login(c, "this", "that"); err != nil {
		t.Error(err)
	}

	tb, err := ioutil.ReadFile(c.TokenFile)
	if err != nil {
		t.Error(err)
	}

	if tbs, expected := string(tb), "some-old-token"; tbs != expected {
		t.Errorf("unexpected token: '%s' is not equal to '%s'", tbs, expected)
	}
}

func TestBadUsername(t *testing.T) {
	c := &TestSessionClient{
		Error: fmt.Errorf("bad login"),
	}

	if err := auth.Login(c, "incorrect", "one"); err == nil {
		t.Error("bad login should produce an error")
	}
}

type TestSessionClient struct {
	Session   *api.Session
	Error     error
	TokenFile string
}

func (s *TestSessionClient) Login(l *api.Login) (*api.Session, error) {
	return s.Session, s.Error
}

func (s *TestSessionClient) GetTokenFile() string {
	return s.TokenFile
}
