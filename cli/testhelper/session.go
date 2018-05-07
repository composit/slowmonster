package testhelper

import (
	"encoding/json"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"

	"github.com/composit/slowmo/cli/pkg/api"
	"github.com/composit/slowmo/cli/pkg/app"
)

//NewTestSession returns a new session that implements
//the provided handler
func NewTestSession(handler http.Handler) *app.Session {
	s, _ := NewTestSessionAndReturner(handler)
	return s
}

//NewTestSessionAndReturner returns a session and its returner separately so returner-specific
//methods can be called
func NewTestSessionAndReturner(handler http.Handler) (*app.Session, *Returner) {
	s := httptest.NewServer(handler)
	r := NewReturner()
	return &app.Session{
		Session:    api.NewSession(s.URL, "/tmp/slowmo-test-token"),
		Interactor: r,
	}, r
}

//UnmarshalBody takes a request body and unmarshals it into a struct
func UnmarshalBody(body io.ReadCloser, a interface{}) error {
	defer body.Close()
	rBody, err := ioutil.ReadAll(body)
	if err != nil {
		return err
	}

	return json.Unmarshal(rBody, &a)
}
