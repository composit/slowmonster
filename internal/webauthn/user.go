package webauthn

import (
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
)

// User is a webauthn.User adapter for our domain user + credentials.
type User struct {
	username    string
	credentials []credentials.Credential
	id          uuid.UUID
}

// NewUser builds a User. Caller fetches credentials via the credentials
// package; passing them in keeps this package free of DB calls.
func NewUser(id uuid.UUID, username string, creds []credentials.Credential) User {
	return User{id: id, username: username, credentials: creds}
}

// WebAuthnID returns the user handle. We use the UUID's raw bytes.
func (u User) WebAuthnID() []byte {
	b, err := u.id.MarshalBinary()
	if err != nil {
		// uuid.MarshalBinary never errors; return nil on the impossible path.
		return nil
	}

	return b
}

// WebAuthnName returns the username.
func (u User) WebAuthnName() string {
	return u.username
}

// WebAuthnDisplayName returns the username (no separate display name on
// users today; revisit if profile data is added).
func (u User) WebAuthnDisplayName() string {
	return u.username
}

// WebAuthnCredentials returns this user's credentials in
// webauthn.Credential form for ceremony input.
func (u User) WebAuthnCredentials() []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(u.credentials))

	for i := range u.credentials {
		c := &u.credentials[i]

		var aaguid []byte

		if c.AAGUID != nil {
			if b, err := c.AAGUID.MarshalBinary(); err == nil {
				aaguid = b
			}
		}

		out = append(out, webauthn.Credential{
			ID:        c.CredentialID,
			PublicKey: c.PublicKey,
			Flags: webauthn.CredentialFlags{
				BackupEligible: c.BackupEligible,
				BackupState:    c.BackupState,
			},
			Authenticator: webauthn.Authenticator{
				AAGUID:    aaguid,
				SignCount: uint32(c.SignCount), //nolint:gosec // sign_count is bigint but bounded by webauthn protocol
			},
		})
	}

	return out
}

// Compile-time interface check.
var _ webauthn.User = User{}
