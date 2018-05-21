package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"testing"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/client"
	"github.com/composit/slowmo/cli/testhelper"
)

const testTokenFile = "/tmp/.test-slowmo-token"

func TestLoginSuccessfully(t *testing.T) {
	s := testhelper.NewTestSession(loginHandler)
	s := TestServer{}

	if err := s.Login(s.Interactor, "this", "that"); err != nil {
		t.Error(err)
	}

	tb, err := ioutil.ReadFile(s.TokenFile)
	if err != nil {
		t.Error(err)
	}

	if tbs, expected := string(tb), "some-old-token"; tbs != expected {
		t.Errorf("unexpected token: '%s' is not equal to '%s'", tbs, expected)
	}
}

func TestBadUsername(t *testing.T) {
	s := testhelper.NewTestSession(loginHandler)

	err := s.Login(s.Interactor, "incorrect", "one")
	if _, ok := err.(*client.AuthenticationError); !ok {
		t.Error("err was not an Authentication Error")
	}
}

type TestServer struct{}

func (s *TestServer) Create(ctx context.Context, l *api.Login) (*api.Session, error) {
	if l.Username != "this" || l.Password != "that" {
		return &Session{}, fmt.Errorf("bad auth")
	}

	return &Session{
		Token: "test token",
	}, nil
}

var loginHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		switch r.RequestURI {
		case "/api/sessions":
			defer r.Body.Close()
			rBody, err := ioutil.ReadAll(r.Body)
			if err != nil {
				panic(err)
			}

			u := struct {
				User client.User `json:"user"`
			}{}

			if err := json.Unmarshal(rBody, &u); err != nil {
				panic(err)
			}

			var resp string
			if u.User.Username == "this" && u.User.Password == "that" {
				w.WriteHeader(http.StatusOK)
				resp = `{"data":{"token":"some-old-token"}}`
			} else {
				w.WriteHeader(http.StatusUnauthorized)
				resp = `{"errors":"failed to authenticate"}`
			}

			w.Write([]byte(resp))
		}

	}
})
