package testhelper

import (
	"encoding/json"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"

	"github.com/composit/slowmo/cli/pkg/app"
	"github.com/composit/slowmo/cli/pkg/auth"
)

//NewTestSession returns a new session that implements
//the provided handler
func NewTestSession(handler http.Handler) *app.Session {
	api := httptest.NewServer(handler)
	return &app.Session{
		API: auth.API{
			URL:       api.URL,
			TokenFile: "/dev/null",
		},
	}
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
