// Package webauthn wraps github.com/go-webauthn/webauthn for the
// slowmonster app: RP configuration, in-memory begin/finish session
// state, and a webauthn.User implementation that loads credentials
// from internal/credentials.
package webauthn

import (
	"fmt"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Config carries the per-environment RP settings.
type Config struct {
	RPDisplayName string
	RPID          string
	RPOrigins     []string
}

// New returns an initialized *webauthn.WebAuthn.
func New(cfg Config) (*webauthn.WebAuthn, error) {
	w, err := webauthn.New(&webauthn.Config{
		RPDisplayName: cfg.RPDisplayName,
		RPID:          cfg.RPID,
		RPOrigins:     cfg.RPOrigins,
	})
	if err != nil {
		return nil, fmt.Errorf("webauthn: configure: %w", err)
	}

	return w, nil
}
