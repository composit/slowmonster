package client

import (
	"context"
	"fmt"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/interact"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
)

const loginPath = "sessions"

//User represents a login user
type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

//AuthenticationError is returned when authentication fails
type AuthenticationError struct {
	Message string
}

func (a *AuthenticationError) Error() string {
	return a.Message
}

//Login calls the API to log a user in
func (s *Session) Login(ui interact.Interactor, name, pwd string) error {
	if name == "" {
		var err error
		name, err = getName(ui)
		if err != nil {
			return errors.Wrap(err, "failed to get username")
		}
	}

	if pwd == "" {
		var err error
		pwd, err = getPwd(ui)
		if err != nil {
			return errors.Wrap(err, "failed to get password")
		}
	}

	resp, err := s.callLogin(name, pwd)
	if err != nil {
		return errors.Wrap(err, "failed to authenticate with the API")
	}

	ui.Displayf("Logged in as %s to %s\n", name, s.BaseURL)

	if err := s.writeToken(resp.Token); err != nil {
		return errors.Wrap(err, "failed to write token")
	}

	return nil
}

func (s *Session) callLogin(name, pwd string) (*api.Session, error) {
	conn, err := grpc.Dial(fmt.Sprintf(":%d", s.Port), grpc.WithInsecure())
	if err != nil {
		return &api.Session{}, errors.Wrap(err, "failed to dial server")
	}
	defer conn.Close()

	c := api.NewSessionsClient(conn)

	l := &api.Login{
		Username: name,
		Password: pwd,
	}

	resp, err := c.Create(context.Background(), l)
	if err != nil {
		return &api.Session{}, errors.Wrap(err, "failed logging in to the server")
	}

	fmt.Printf("###### resp: %#v\n", resp)
	return resp, nil
}

func getName(ui interact.Interactor) (string, error) {
	ui.Display("Username, please: ")

	return ui.Read()
}

func getPwd(ui interact.Interactor) (string, error) {
	ui.Display("Password, please: ")

	return ui.ReadPassword()
}
