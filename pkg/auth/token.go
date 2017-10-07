package auth

import "io/ioutil"

func (s *Session) WriteToken(token string) error {
	return ioutil.WriteFile(s.TokenFile, []byte(token), 0600)
}

func (s *Session) ReadToken() (string, error) {
	tb, err := ioutil.ReadFile(s.TokenFile)
	return string(tb), err
}
