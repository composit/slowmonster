package api

import (
	"context"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
)

// GetVersion reports the server's stamped build version and build time. It is
// on the auth interceptor's noAuth allowlist: it exposes nothing sensitive and
// must work before login (e.g. for `slowmo version`).
func (s *Server) GetVersion(_ context.Context, _ *GetVersionRequest) (*GetVersionResponse, error) {
	return &GetVersionResponse{
		Version:   version.Version,
		BuildTime: version.BuildTime,
	}, nil
}
