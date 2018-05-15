package app

import (
	"github.com/composit/slowmo/cli/pkg/client"
	"github.com/composit/slowmo/cli/pkg/interact"
)

//Session represents the user's current session environment, including their authentication, API information, and ways of interacting with the CLI
type Session struct {
	*client.Session
	interact.Interactor
}
