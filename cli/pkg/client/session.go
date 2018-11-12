package client

import (
	"fmt"

	"github.com/pkg/errors"
	"google.golang.org/grpc"
)

//Session represents a session with the API endpoint
type Session struct {
	Conn      *grpc.ClientConn
	TokenFile string
}

//NewSession opens a connection to the API and returns a populated session
func NewSession(baseURL string, port int, tokenFile string) (*Session, error) {
	conn, err := grpc.Dial(fmt.Sprintf("%s:%d", baseURL, port), grpc.WithInsecure())
	if err != nil {
		return &Session{}, errors.Wrap(err, "failed to dial server")
	}

	return &Session{
		Conn:      conn,
		TokenFile: tokenFile,
	}, nil
}

//CloseConn closes the client connection to the API
func (s *Session) CloseConn() error {
	if s == nil || s.Conn == nil {
		return nil
	}

	if err := s.Conn.Close(); err != nil {
		return errors.Wrap(err, "error closing API connection")
	}

	return nil
}
