package api

import "git.sr.ht/~mr_mattr/slowmonster/internal/auth"

// RealAuth implements Authenticator using the auth package.
type RealAuth struct{}

// Login delegates to auth.Login.
func (RealAuth) Login(username, password, privateKeyFile string) (auth.Session, error) {
	return auth.Login(username, password, privateKeyFile)
}
