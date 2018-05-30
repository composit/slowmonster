package auth

import (
	"io/ioutil"

	"github.com/composit/slowmo/cli/pkg/client"
)

func writeToken(s *client.Session, token string) error {
	return ioutil.WriteFile(s.TokenFile, []byte(token), 0600)
}

func readToken(s *client.Session) (string, error) {
	tb, err := ioutil.ReadFile(s.TokenFile)
	return string(tb), err
}
