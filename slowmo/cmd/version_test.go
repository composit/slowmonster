package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

type fakeVersionClient struct {
	resp *api.GetVersionResponse
	err  error
}

func (f *fakeVersionClient) ServerVersion() (*api.GetVersionResponse, error) {
	return f.resp, f.err
}

func TestRunVersionShowsClientAndServer(t *testing.T) {
	t.Parallel()

	fake := &fakeVersionClient{resp: &api.GetVersionResponse{
		Version:   "v1.2.3",
		BuildTime: "2026-07-29T18:04:11Z",
	}}
	u := testhelper.NewReturner()

	if err := runVersion(fake, u); err != nil {
		t.Fatalf("runVersion() error = %v", err)
	}

	out := u.Output()

	if !strings.Contains(out, "slowmo (client):") {
		t.Errorf("output missing client line; got %q", out)
	}

	if !strings.Contains(out, "v1.2.3 (built 2026-07-29T18:04:11Z)") {
		t.Errorf("output missing server version; got %q", out)
	}
}

func TestRunVersionServerWithoutBuildTime(t *testing.T) {
	t.Parallel()

	fake := &fakeVersionClient{resp: &api.GetVersionResponse{Version: "v1.2.3"}}
	u := testhelper.NewReturner()

	if err := runVersion(fake, u); err != nil {
		t.Fatalf("runVersion() error = %v", err)
	}

	if out := u.Output(); strings.Contains(out, "(built") {
		t.Errorf("expected no build-time parenthetical; got %q", out)
	}
}

func TestRunVersionServerUnavailableIsNotAnError(t *testing.T) {
	t.Parallel()

	fake := &fakeVersionClient{err: errTestBoom}
	u := testhelper.NewReturner()

	if err := runVersion(fake, u); err != nil {
		t.Fatalf("runVersion() error = %v, want nil (server errors are warnings)", err)
	}

	out := u.Output()

	if !strings.Contains(out, "slowmo (client):") {
		t.Errorf("client line must print even when server is down; got %q", out)
	}

	if !strings.Contains(out, "unavailable") {
		t.Errorf("output missing server warning; got %q", out)
	}
}
