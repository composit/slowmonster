package app

import "github.com/composit/slowmo/cli/pkg/interact"

//Session holds the details of the current session environment
type Session struct {
	*auth.API
	*interact.Interactor
}
