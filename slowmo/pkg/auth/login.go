package auth

import (
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/pkg/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/pkg/ui"
)

//Login calls the API to log a user in and writes the token to the tokenfile
func Login(c client.SessionClient, u ui.Interactor, name, pwd string) error {
	if name == "" {
		var err error
		name, err = getName(u)
		if err != nil {
			return fmt.Errorf("failed to get username: %w", err)
		}
	}

	if pwd == "" {
		var err error
		pwd, err = getPwd(u)
		if err != nil {
			return fmt.Errorf("failed to get password: %w", err)
		}
	}

	q := api.Login{
		Username: name,
		Password: pwd,
	}
	resp, err := c.Login(&q)
	if err != nil {
		return fmt.Errorf("failed to authenticate with the API: %w", err)
	}

	u.Displayf("Logged in as %s\n", name)

	if err := writeToken(c.GetTokenFile(), resp.Token); err != nil {
		return fmt.Errorf("failed to write token: %w", err)
	}

	return nil
}

func getName(u ui.Interactor) (string, error) {
	u.Display("Username, please: ")

	return u.Read()
}

func getPwd(u ui.Interactor) (string, error) {
	u.Display("Password, please: ")

	return u.ReadPassword()
}
