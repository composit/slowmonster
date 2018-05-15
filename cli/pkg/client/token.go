package client

import "io/ioutil"

func (s *Session) writeToken(token string) error {
	return ioutil.WriteFile(s.TokenFile, []byte(token), 0600)
}

func (s *Session) readToken() (string, error) {
	tb, err := ioutil.ReadFile(s.TokenFile)
	return string(tb), err
}
