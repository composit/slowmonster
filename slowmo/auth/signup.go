package auth

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Signup calls the API to create a new user record
func Signup(ctx context.Context, c client.UserClient, u ui.Interactor, name, pwd string) error {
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

	q := api.User{
		Username: name,
		Password: pwd,
	}

	_, err := c.Signup(ctx, &q)
	if err != nil {
		return fmt.Errorf("failed to create the new user record: %w", err)
	}

	u.Displayf("Created user %s. You can now log in as your new user.\n", name)

	return nil
}
