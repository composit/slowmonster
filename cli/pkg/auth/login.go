package auth

import (
	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/client"
	"github.com/composit/slowmo/cli/pkg/ui"
	"github.com/pkg/errors"
)

//Login calls the API to log a user in and writes the token to the tokenfile
func Login(c client.SessionClient, name, pwd string) error {
	if name == "" {
		var err error
		name, err = getName()
		if err != nil {
			return errors.Wrap(err, "failed to get username")
		}
	}

	if pwd == "" {
		var err error
		pwd, err = getPwd()
		if err != nil {
			return errors.Wrap(err, "failed to get password")
		}
	}

	q := api.Login{
		Username: name,
		Password: pwd,
	}
	resp, err := c.Login(&q)
	if err != nil {
		return errors.Wrap(err, "failed to authenticate with the API")
	}

	ui.UI.Displayf("Logged in as %s\n", name)

	if err := writeToken(c.GetTokenFile(), resp.Token); err != nil {
		return errors.Wrap(err, "failed to write token")
	}

	return nil
}

func getName() (string, error) {
	ui.UI.Display("Username, please: ")

	return ui.UI.Read()
}

func getPwd() (string, error) {
	ui.UI.Display("Password, please: ")

	return ui.UI.ReadPassword()
}
