package slowmo

import "io/ioutil"

func (s *SlowMo) WriteToken(token string) error {
	return ioutil.WriteFile(s.TokenFile, []byte(token), 0600)
}

func (s *SlowMo) ReadToken() (string, error) {
	tb, err := ioutil.ReadFile(s.TokenFile)
	return string(tb), err
}
