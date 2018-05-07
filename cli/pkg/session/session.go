package main

import (
	"time"

	"github.com/composit/slowmo/cli/pkg/interact"
)

//Session represents the user's current session environment, including their authentication, API information, and ways of interacting with the CLI
type Session struct {
	*auth.API
	*interact.Interactor
}

//NewSession returns a populated session
func NewSession(u, t, e string, l *time.Location) *Session {
	return &Session{
		API:        auth.NewAPI(u, t),
		Interactor: interact.NewTerminal(e, l),
	}
}
