package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// DeviceCodeConfig is the surface DeviceCodeLogin needs. All callers
// supply a real *http.Client via Client (or accept the default
// http.DefaultClient); tests inject fakes for OpenBrowser and Sleep so
// they don't block.
type DeviceCodeConfig struct {
	Client      *http.Client
	OpenBrowser func(string) error
	Sleep       func(time.Duration)
	BaseURL     string
	ClientName  string
	TokenFile   string
}

type deviceCodeResp struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type tokenResp struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Error       string `json:"error"`
}

const (
	grantTypeDeviceCode = "urn:ietf:params:oauth:grant-type:device_code"

	// slowDownBump is added to the poll interval on an OAuth "slow_down" response.
	slowDownBump = 5 * time.Second
)

// Device-code flow errors.
var (
	ErrDeviceApprovalDenied = errors.New("device approval denied")
	ErrDeviceCodeExpired    = errors.New("device code expired before approval")
	ErrDeviceCodeTimedOut   = errors.New("device code flow timed out")
	ErrNilOAuthResponse     = errors.New("nil response from oauth endpoint")
)

// DeviceCodeLogin runs the full RFC 8628 flow.
func DeviceCodeLogin(ctx context.Context, cfg DeviceCodeConfig, u ui.Interactor) error {
	if cfg.Client == nil {
		cfg.Client = http.DefaultClient
	}

	if cfg.OpenBrowser == nil {
		cfg.OpenBrowser = func(string) error { return nil }
	}

	if cfg.Sleep == nil {
		cfg.Sleep = time.Sleep
	}

	dc, err := requestDeviceCode(ctx, cfg)
	if err != nil {
		return err
	}

	verifyURI := absoluteURL(cfg.BaseURL, dc.VerificationURI)
	verifyURIComplete := absoluteURL(cfg.BaseURL, dc.VerificationURIComplete)

	u.Displayf("To log in with a passkey, visit:\n\n%s\n\n", verifyURIComplete)
	u.Displayf("(Or enter the code manually at %s — code: %s)\n", verifyURI, dc.UserCode)

	if openErr := cfg.OpenBrowser(verifyURIComplete); openErr != nil {
		u.Displayln("warning: could not open browser:", openErr)
		u.Displayln("Visit the URL above to continue.")
	}

	u.Displayln("Waiting for approval...")

	return pollForToken(ctx, cfg, dc, u)
}

// pollForToken polls the token endpoint until approval, denial, or expiry.
func pollForToken(ctx context.Context, cfg DeviceCodeConfig, dc *deviceCodeResp, u ui.Interactor) error {
	interval := time.Duration(dc.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)

	for time.Now().Before(deadline) {
		if interval > 0 {
			cfg.Sleep(interval)
		}

		tr, pollErr := pollToken(ctx, cfg, dc.DeviceCode)
		if pollErr != nil {
			return pollErr
		}

		done, err := processPollResult(cfg, tr, &interval, u)
		if err != nil {
			return err
		}

		if done {
			return nil
		}
	}

	return ErrDeviceCodeTimedOut
}

// processPollResult interprets a single token-endpoint response. It returns
// done=true once a token has been written, or an error on terminal failures.
func processPollResult(cfg DeviceCodeConfig, tr *tokenResp, interval *time.Duration, u ui.Interactor) (bool, error) {
	if tr.AccessToken != "" {
		if writeErr := writeToken(cfg.TokenFile, tr.AccessToken); writeErr != nil {
			return false, fmt.Errorf("writing token: %w", writeErr)
		}

		u.Displayf("Token saved to %s.\n", cfg.TokenFile)

		return true, nil
	}

	switch tr.Error {
	case "authorization_pending":
		// keep polling
	case "slow_down":
		*interval += slowDownBump
	case "access_denied":
		return false, ErrDeviceApprovalDenied
	case "expired_token":
		return false, ErrDeviceCodeExpired
	default:
		return false, fmt.Errorf("oauth token error: %s", tr.Error) //nolint:err113 // upstream error string
	}

	return false, nil
}

// absoluteURL resolves ref against base so a server that returns just a
// path (e.g. "/activate?code=...") still produces a full URL the user
// can click.
func absoluteURL(base, ref string) string {
	b, berr := url.Parse(base)

	r, rerr := url.Parse(ref)
	if berr != nil || rerr != nil {
		return ref
	}

	return b.ResolveReference(r).String()
}

func requestDeviceCode(ctx context.Context, cfg DeviceCodeConfig) (*deviceCodeResp, error) {
	body, err := json.Marshal(map[string]string{"client_name": cfg.ClientName})
	if err != nil {
		return nil, fmt.Errorf("marshaling device code request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		cfg.BaseURL+"/oauth/device/code", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("device code request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := cfg.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("device code POST: %w", err)
	}

	if resp == nil {
		return nil, fmt.Errorf("device code POST: %w", ErrNilOAuthResponse)
	}

	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.WarnContext(ctx, "closing oauth response body", "error", cerr)
		}
	}()

	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("device code read: %w", readErr)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("device code status %d: %s", resp.StatusCode, raw) //nolint:err113 // upstream error
	}

	var dc deviceCodeResp
	if jsonErr := json.Unmarshal(raw, &dc); jsonErr != nil {
		return nil, fmt.Errorf("device code parse: %w", jsonErr)
	}

	return &dc, nil
}

func pollToken(ctx context.Context, cfg DeviceCodeConfig, deviceCode string) (*tokenResp, error) {
	form := url.Values{}
	form.Set("grant_type", grantTypeDeviceCode)
	form.Set("device_code", deviceCode)
	body := []byte(form.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		cfg.BaseURL+"/oauth/token", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := cfg.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token POST: %w", err)
	}

	if resp == nil {
		return nil, fmt.Errorf("token POST: %w", ErrNilOAuthResponse)
	}

	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.WarnContext(ctx, "closing oauth response body", "error", cerr)
		}
	}()

	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("token read: %w", readErr)
	}

	var tr tokenResp
	if jsonErr := json.Unmarshal(raw, &tr); jsonErr != nil {
		return nil, fmt.Errorf("token parse: %w", jsonErr)
	}

	return &tr, nil
}
