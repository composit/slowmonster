package auth_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

// errLaunchFailed stands in for a browser-launch failure in tests.
var errLaunchFailed = errors.New("no browser launcher found")

func encodeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()

	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

// writeDeviceCode writes the standard device-code response used by most tests.
func writeDeviceCode(t *testing.T, w http.ResponseWriter) {
	t.Helper()

	encodeJSON(t, w, map[string]any{
		"device_code":               "slm_dc_test",
		"user_code":                 "ABCD-EFGH",
		"verification_uri":          "http://example/activate",
		"verification_uri_complete": "http://example/activate?code=ABCD-EFGH",
		"expires_in":                600,
		"interval":                  0, // make the poll loop fire fast
	})
}

func TestDeviceCodeLogin_HappyPath(t *testing.T) {
	t.Parallel()

	var polls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeDeviceCode(t, w)
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		n := polls.Add(1)
		if n < 2 {
			w.WriteHeader(http.StatusBadRequest)
			encodeJSON(t, w, map[string]string{"error": "authorization_pending"})

			return
		}

		encodeJSON(t, w, map[string]string{
			"access_token": "slm_thisisreal",
			"token_type":   "bearer",
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	u := testhelper.NewReturner()

	err := auth.DeviceCodeLogin(t.Context(), auth.DeviceCodeConfig{
		BaseURL:     srv.URL,
		ClientName:  "test-client",
		TokenFile:   tokenFile,
		OpenBrowser: func(string) error { return nil },
		Sleep:       func(time.Duration) {},
	}, u)
	if err != nil {
		t.Fatalf("DeviceCodeLogin: %v", err)
	}

	b, readErr := os.ReadFile(tokenFile) //nolint:gosec // path built from test temp dir
	if readErr != nil {
		t.Fatalf("read token: %v", readErr)
	}

	if got, want := strings.TrimSpace(string(b)), "slm_thisisreal"; got != want {
		t.Fatalf("token = %q, want %q", got, want)
	}
}

func TestDeviceCodeLogin_WarnsWhenBrowserOpenFails(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		writeDeviceCode(t, w)
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		encodeJSON(t, w, map[string]string{
			"access_token": "slm_thisisreal",
			"token_type":   "bearer",
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	u := testhelper.NewReturner()

	err := auth.DeviceCodeLogin(t.Context(), auth.DeviceCodeConfig{
		BaseURL:     srv.URL,
		ClientName:  "test-client",
		TokenFile:   tokenFile,
		OpenBrowser: func(string) error { return errLaunchFailed },
		Sleep:       func(time.Duration) {},
	}, u)
	if err != nil {
		t.Fatalf("DeviceCodeLogin must succeed despite browser failure: %v", err)
	}

	out := u.Output()
	if !strings.Contains(out, "could not open browser") {
		t.Fatalf("output missing browser warning; got: %s", out)
	}

	if !strings.Contains(out, "no browser launcher found") {
		t.Fatalf("output missing launch error detail; got: %s", out)
	}
}

func TestDeviceCodeLogin_AccessDenied(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		writeDeviceCode(t, w)
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(t, w, map[string]string{"error": "access_denied"})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	u := testhelper.NewReturner()

	err := auth.DeviceCodeLogin(t.Context(), auth.DeviceCodeConfig{
		BaseURL:     srv.URL,
		ClientName:  "test-client",
		TokenFile:   tokenFile,
		OpenBrowser: func(string) error { return nil },
		Sleep:       func(time.Duration) {},
	}, u)
	if err == nil {
		t.Fatal("expected error on access_denied")
	}

	if !strings.Contains(err.Error(), "denied") {
		t.Fatalf("error did not mention denial: %v", err)
	}
}

func TestDeviceCodeLogin_PathOnlyURIResolvedAgainstBaseURL(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		encodeJSON(t, w, map[string]any{
			"device_code":               "slm_dc_test",
			"user_code":                 "ABCD-EFGH",
			"verification_uri":          "/activate",
			"verification_uri_complete": "/activate?code=ABCD-EFGH",
			"expires_in":                600,
			"interval":                  0,
		})
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		encodeJSON(t, w, map[string]string{
			"access_token": "slm_thisisreal",
			"token_type":   "bearer",
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	var openedURL string

	u := testhelper.NewReturner()

	err := auth.DeviceCodeLogin(t.Context(), auth.DeviceCodeConfig{
		BaseURL:    srv.URL,
		ClientName: "test-client",
		TokenFile:  tokenFile,
		OpenBrowser: func(s string) error {
			openedURL = s

			return nil
		},
		Sleep: func(time.Duration) {},
	}, u)
	if err != nil {
		t.Fatalf("DeviceCodeLogin: %v", err)
	}

	wantComplete := srv.URL + "/activate?code=ABCD-EFGH"
	wantBase := srv.URL + "/activate"

	if !strings.Contains(u.Output(), wantComplete) {
		t.Fatalf("display missing full complete URL %q; got: %s", wantComplete, u.Output())
	}

	if !strings.Contains(u.Output(), wantBase) {
		t.Fatalf("display missing full verification URL %q; got: %s", wantBase, u.Output())
	}

	if openedURL != wantComplete {
		t.Fatalf("OpenBrowser called with %q, want %q", openedURL, wantComplete)
	}
}

func TestDeviceCodeLogin_SlowDownBumps(t *testing.T) {
	t.Parallel()

	var responseOrder atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/device/code", func(w http.ResponseWriter, _ *http.Request) {
		writeDeviceCode(t, w)
	})

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		idx := responseOrder.Add(1)
		switch idx {
		case 1:
			w.WriteHeader(http.StatusBadRequest)
			encodeJSON(t, w, map[string]string{"error": "slow_down"})
		default:
			encodeJSON(t, w, map[string]string{ //nolint:gosec // test token, not a real credential
				"access_token": "slm_after_slow",
				"token_type":   "bearer",
			})
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	tokenFile := filepath.Join(tmp, "token")

	var sleeps []time.Duration

	err := auth.DeviceCodeLogin(t.Context(), auth.DeviceCodeConfig{
		BaseURL:     srv.URL,
		ClientName:  "test-client",
		TokenFile:   tokenFile,
		OpenBrowser: func(string) error { return nil },
		Sleep: func(d time.Duration) {
			sleeps = append(sleeps, d)
		},
	}, testhelper.NewReturner())
	if err != nil {
		t.Fatalf("DeviceCodeLogin: %v", err)
	}

	// After slow_down, the CLI must add 5s to its next sleep.
	foundBump := false

	for _, s := range sleeps {
		if s >= 5*time.Second {
			foundBump = true
		}
	}

	if !foundBump {
		t.Fatalf("expected a sleep >= 5s after slow_down; got %v", sleeps)
	}
}
