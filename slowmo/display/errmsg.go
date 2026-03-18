// Package display provides formatting utilities for CLI output.
package display

import (
	"errors"
	"fmt"
	"io"
)

// ErrAPIResponse is the base error for API response errors.
var ErrAPIResponse = errors.New("API response error")

// BodyErrs returns an error returned in the body of an API request
func BodyErrs(body io.ReadCloser, event string) error {
	defer func() {
		if err := body.Close(); err != nil {
			fmt.Printf("failed closing response body: %v\n", err) //nolint:forbidigo // CLI output
		}
	}()

	rBody, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("failed reading error response from the server: %w", err)
	}

	return fmt.Errorf("there was an error %s: %s: %w", event, string(rBody), ErrAPIResponse)
}
