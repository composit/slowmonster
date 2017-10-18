package auth

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/pkg/errors"
)

const apiPath = "api"

type Session struct {
	BaseURL   string
	TokenFile string
}

func NewSession(baseURL, tokenFile string) *Session {
	return &Session{
		BaseURL:   baseURL,
		TokenFile: tokenFile,
	}
}

func (s *Session) Do(req *http.Request) (*http.Response, error) {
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
