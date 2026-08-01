package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// VersionClient is the interface to the version API.
type VersionClient interface {
	ServerVersion() (*api.GetVersionResponse, error)
}

// ServerVersion returns the server's stamped build version information.
func (s *Session) ServerVersion() (*api.GetVersionResponse, error) {
	resp, err := s.version.GetVersion(context.Background(), &api.GetVersionRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling GetVersion: %w", err)
	}

	return resp, nil
}
