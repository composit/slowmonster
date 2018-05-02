package testhelper

import (
	"encoding/json"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/composit/slowmo/cli/pkg/auth"
)

//NewTestSession returns a new session that implements
//the provided handler
func NewTestSession(handler http.Handler) *auth.Session {
	api := httptest.NewServer(handler)
	return auth.NewSession(api.URL, "/dev/null", time.Local)
}

//UnmarshalBody takes a request body and unmarshals it into a struct
func UnmarshalBody(body io.ReadCloser, a interface{}) error {
	defer body.Close()
	rBody, err := ioutil.ReadAll(body)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(rBody, &a); err != nil {
		return err
	}

	return nil
}
