package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pkg/errors"
)

const apiPath = "api"

type Session struct {
	BaseURL   string
	TokenFile string
	Location  *time.Location
}

func NewSession(baseURL, tokenFile string, loc *time.Location) *Session {
	return &Session{
		BaseURL:   baseURL,
		TokenFile: tokenFile,
		Location:  loc,
	}
}

func (s *Session) Do(body interface{}, method string, paths ...string) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, errors.Wrap(err, "failed to build the request body")
	}

	req, err := http.NewRequest(method, s.URL(paths...), bytes.NewBuffer(b))
	if err != nil {
		return nil, errors.Wrap(err, "failed building request")
	}

	req.Header.Set("Content-Type", "application/json")
	s.setAuth(req)
	client := &http.Client{}

	return client.Do(req)
}

func (s *Session) setAuth(req *http.Request) error {
	token, err := s.readToken()
	if err != nil {
		return errors.Wrap(err, "failed to read authorization token. Are you logged in?")
	}

	req.Header.Set("Authorization", fmt.Sprintf("Token token=\"%s\"", token))
	return nil
}

func (s *Session) URL(paths ...string) string {
	path := strings.Join(paths, "/")
	return fmt.Sprintf("%s/%s/%s", s.BaseURL, apiPath, path)
}
