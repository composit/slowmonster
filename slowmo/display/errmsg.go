// Package display provides formatting utilities for CLI output.
package display

import (
	"errors"
	"fmt"
	"io"
)

// BodyErrs returns an error returned in the body of an API request
func BodyErrs(body io.ReadCloser, event string) error {
	defer func() {
		_ = body.Close()
	}()

	rBody, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("failed reading error response from the server: %w", err)
	}

	return fmt.Errorf("there was an error %s: %w", event, errors.New(string(rBody)))
}
