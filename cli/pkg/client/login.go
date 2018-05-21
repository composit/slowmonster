package client

import (
	"context"
	"fmt"

	"github.com/composit/slowmo/api"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
)

//Login calls the login method on the API
func (s *Session) Login(l *api.Login) (*api.Session, error) {
	conn, err := grpc.Dial(fmt.Sprintf(":%d", s.Port), grpc.WithInsecure())
	if err != nil {
		return &api.Session{}, errors.Wrap(err, "failed to dial server")
	}
	defer conn.Close()

	c := api.NewSessionServClient(conn)

	resp, err := c.Create(context.Background(), l)
	if err != nil {
		return &api.Session{}, errors.Wrap(err, "failed logging in to the server")
	}

	fmt.Printf("###### resp: %#v\n", resp)
	return resp, nil
}
