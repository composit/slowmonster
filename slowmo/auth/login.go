package auth

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Login calls the API to log a user in and writes the token to the tokenfile
func Login(ctx context.Context, c client.SessionClient, u ui.Interactor, name, pwd string) error {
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

	resp, err := c.Login(ctx, &q)
	if err != nil {
		return fmt.Errorf("failed to authenticate with the API: %w", err)
	}

	u.Displayf("Logged in as %s\n", name)

	if writeErr := writeToken(c.GetTokenFile(), resp.GetToken()); writeErr != nil {
		return fmt.Errorf("failed to write token: %w", writeErr)
	}

	return nil
}

func getName(u ui.Interactor) (string, error) {
	u.Display("Username, please: ")

	result, err := u.Read()
	if err != nil {
		return "", fmt.Errorf("failed to read username: %w", err)
	}

	return result, nil
}

func getPwd(u ui.Interactor) (string, error) {
	u.Display("Password, please: ")

	result, err := u.ReadPassword()
	if err != nil {
		return "", fmt.Errorf("failed to read password: %w", err)
	}

	return result, nil
}
