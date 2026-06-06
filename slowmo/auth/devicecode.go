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
	Ctx         context.Context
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

const grantTypeDeviceCode = "urn:ietf:params:oauth:grant-type:device_code"

// DeviceCodeLogin runs the full RFC 8628 flow.
func DeviceCodeLogin(cfg DeviceCodeConfig, u ui.Interactor) error {
	if cfg.Client == nil {
		cfg.Client = http.DefaultClient
	}

	if cfg.OpenBrowser == nil {
		cfg.OpenBrowser = func(string) error { return nil }
	}

	if cfg.Sleep == nil {
		cfg.Sleep = time.Sleep
	}

	if cfg.Ctx == nil {
		cfg.Ctx = context.Background()
	}

	dc, err := requestDeviceCode(cfg)
	if err != nil {
		return err
	}

	verifyURI := absoluteURL(cfg.BaseURL, dc.VerificationURI)
	verifyURIComplete := absoluteURL(cfg.BaseURL, dc.VerificationURIComplete)

	u.Displayf("Visit %s to log in.\n", verifyURIComplete)
	u.Displayf("(Or enter the code manually at %s — code: %s)\n", verifyURI, dc.UserCode)

	_ = cfg.OpenBrowser(verifyURIComplete)

	u.Displayln("Waiting for approval...")

	interval := time.Duration(dc.Interval) * time.Second

	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)

	for time.Now().Before(deadline) {
		if interval > 0 {
			cfg.Sleep(interval)
		}

		tr, pollErr := pollToken(cfg, dc.DeviceCode)
		if pollErr != nil {
			return pollErr
		}

		if tr.AccessToken != "" {
			if writeErr := writeToken(cfg.TokenFile, tr.AccessToken); writeErr != nil {
				return fmt.Errorf("writing token: %w", writeErr)
			}

			u.Displayf("Token saved to %s.\n", cfg.TokenFile)

			return nil
		}

		switch tr.Error {
		case "authorization_pending":
			// keep polling
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return errors.New("device approval denied")
		case "expired_token":
			return errors.New("device code expired before approval")
		default:
			return fmt.Errorf("oauth token error: %s", tr.Error) //nolint:err113 // upstream error string
		}
	}

	return errors.New("device code flow timed out")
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

func requestDeviceCode(cfg DeviceCodeConfig) (*deviceCodeResp, error) {
	body, _ := json.Marshal(map[string]string{"client_name": cfg.ClientName})

	req, err := http.NewRequestWithContext(cfg.Ctx, http.MethodPost,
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
		return nil, errors.New("device code POST: nil response")
	}

	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.WarnContext(cfg.Ctx, "closing oauth response body", "error", cerr)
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

func pollToken(cfg DeviceCodeConfig, deviceCode string) (*tokenResp, error) {
	form := url.Values{}
	form.Set("grant_type", grantTypeDeviceCode)
	form.Set("device_code", deviceCode)
	body := []byte(form.Encode())

	req, err := http.NewRequestWithContext(cfg.Ctx, http.MethodPost,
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
		return nil, errors.New("token POST: nil response")
	}

	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.WarnContext(cfg.Ctx, "closing oauth response body", "error", cerr)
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
