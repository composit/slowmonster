package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

// Terminal allows command-line interaction with the user
type Terminal struct {
	loc    *time.Location
	editor string
}

// NewTerminal returns a new terminal instance with the provided editor
func NewTerminal(e string, l *time.Location) *Terminal {
	return &Terminal{
		editor: e,
		loc:    l,
	}
}

// SetLocation sets the client's local location
func (t *Terminal) SetLocation(l *time.Location) {
	t.loc = l
}

// Location returns the user's location (to determine timezone)
func (t *Terminal) Location() *time.Location {
	return t.loc
}

// Wait displays a message and waits for the user to press enter
func (t *Terminal) Wait() error {
	fmt.Println("Press enter to continue, Ctrl-c to exit") //nolint:forbidigo // CLI output

	reader := bufio.NewReader(os.Stdin)

	_, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("error waiting for user input: %w", err)
	}

	return nil
}

// Edit opens contents in an editor and allows the user to edit them.
// ext sets the temp file extension for editor filetype detection (e.g. ".yaml", ".md").
func (t *Terminal) Edit(og []byte, ext string) ([]byte, error) {
	fileName, err := setupFile(og, ext)
	if err != nil {
		return []byte{}, fmt.Errorf("error setting up a file to edit: %w", err)
	}

	if editErr := editFile(fileName, t.editor); editErr != nil {
		return []byte{}, fmt.Errorf("error editing file: %w", editErr)
	}

	content, err := os.ReadFile(fileName) //nolint:gosec // file path comes from our own temp file
	if err != nil {
		return nil, fmt.Errorf("error reading edited file: %w", err)
	}

	return content, nil
}

func setupFile(contents []byte, ext string) (string, error) {
	f, err := os.CreateTemp("", "slowmo-*"+ext)
	if err != nil {
		return "", fmt.Errorf("error opening temporary file to edit: %w", err)
	}

	if _, writeErr := f.Write(contents); writeErr != nil {
		return "", fmt.Errorf("error writing contents to temporary file: %w", writeErr)
	}

	return f.Name(), nil
}

func editFile(fileName, editor string) error {
	cmd := exec.CommandContext(context.Background(), editor, fileName) //nolint:gosec // editor comes from user config
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("error starting editor: %w", err)
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("error waiting for editor: %w", err)
	}

	return nil
}

// Select presents items to the user via fzf for interactive selection.
// Returns ErrSelectionCanceled if the user cancels (Esc/Ctrl-C),
// or falls back to an error if fzf is not available or stdin is not a TTY.
func (t *Terminal) Select(items []string) (string, error) {
	if !term.IsTerminal(syscall.Stdin) {
		return "", fmt.Errorf("interactive selection requires a terminal: %w", ErrSelectionCanceled)
	}

	fzfPath, err := exec.LookPath("fzf")
	if err != nil {
		return "", fmt.Errorf("fzf not found: %w", err)
	}

	cmd := exec.CommandContext(context.Background(), fzfPath, "--height=~50%", "--reverse") //nolint:gosec // fzfPath comes from exec.LookPath
	cmd.Stdin = strings.NewReader(strings.Join(items, "\n"))
	cmd.Stderr = os.Stderr

	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 130 {
			return "", ErrSelectionCanceled
		}

		return "", ErrSelectionCanceled
	}

	return strings.TrimSpace(string(out)), nil
}

// Display displays a string
func (t *Terminal) Display(a ...any) {
	fmt.Print(a...) //nolint:forbidigo // CLI output
}

// Displayf displays an interpolated string
func (t *Terminal) Displayf(c string, a ...any) {
	fmt.Printf(c, a...) //nolint:forbidigo // CLI output
}

// Displayln displays a string followed by a carriage return
func (t *Terminal) Displayln(a ...any) {
	fmt.Println(a...) //nolint:forbidigo // CLI output
}

// Read reads from stdin until a carriage return, then trims any whitespace
func (t *Terminal) Read() (string, error) {
	reader := bufio.NewReader(os.Stdin)

	e, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("username broke a thing: %w", err)
	}

	return strings.TrimSpace(e), nil
}

// ReadPassword reads from stdin, not displaying the results to the terminal, until a carriage return, then trims any whitespace
func (t *Terminal) ReadPassword() (string, error) {
	bytePassword, err := term.ReadPassword(syscall.Stdin)

	fmt.Println("") //nolint:forbidigo // CLI output, newline after password input

	if err != nil {
		return "", fmt.Errorf("password broke a thing: %w", err)
	}

	return strings.TrimSpace(string(bytePassword)), nil
}
