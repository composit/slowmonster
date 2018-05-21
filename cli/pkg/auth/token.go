package auth

import (
	"io/ioutil"

	"github.com/composit/slowmo/cli/pkg/client"
)

func (s *client.Session) writeToken(token string) error {
	return ioutil.WriteFile(s.TokenFile, []byte(token), 0600)
}

func (s *client.Session) readToken() (string, error) {
	tb, err := ioutil.ReadFile(s.TokenFile)
	return string(tb), err
}
