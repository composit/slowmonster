package auth_test

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/stretchr/testify/assert"
)

const testTokenFile = "/tmp/.test-slowmo-token"

func TestLoginSuccessfully(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, testTokenFile, time.Local)

	if err := s.Login("this", "that"); err != nil {
		t.Error(err)
	}

	tb, err := ioutil.ReadFile(s.TokenFile)
	if err != nil {
		t.Error(err)
	}

	assert.Equal(t, "some-old-token", string(tb))
}

func TestBadUsername(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null", time.Local)

	err := s.Login("incorrect", "one")
	_, ok := err.(*auth.AuthenticationError)

	assert.True(t, ok)
}

func SMStub() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			switch r.RequestURI {
			case "/api/sessions":
				defer r.Body.Close()
				rBody, err := ioutil.ReadAll(r.Body)
				if err != nil {
					panic(err)
				}

				u := struct {
					User auth.User `json:"user"`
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
	}))
}
