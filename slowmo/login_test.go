package slowmo_test

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/composit/slowmo/slowmo"
	"github.com/stretchr/testify/assert"
)

func TestDoSuccessfully(t *testing.T) {
	api := SMStub()
	sm := slowmo.NewSlowMo(api.URL)

	token, err := sm.Do("this", "that")
	if err != nil {
		t.Error(err)
	}

	assert.Equal(t, "some-old-token", token)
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
					User slowmo.User `json:"user"`
				}{}

				if err := json.Unmarshal(rBody, &u); err != nil {
					panic(err)
				}

				if u.User.Username == "this" && u.User.Password == "that" {
					w.WriteHeader(http.StatusOK)
					resp := `{"data":{"token":"some-old-token"}}`
					w.Write([]byte(resp))
				}
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(""))
			}

		}
	}))
}
