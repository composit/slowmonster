// Package sync provides filesystem-based ticket synchronization between
// a local XDG data directory and the slowmonster gRPC server.
package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	homedir "github.com/mitchellh/go-homedir"
)

const (
	ticketsDir = "slowmo/tickets"
	shortIDLen = 8
)

// ResolveDataDir returns override if non-empty, otherwise falls back to DataDir.
func ResolveDataDir(override string) (string, error) {
	if override != "" {
		return homedir.Expand(override)
	}

	return DataDir()
}

// DataDir returns the base tickets directory under XDG_DATA_HOME.
// Defaults to ~/.local/share/slowmo/tickets/.
func DataDir() (string, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := homedir.Dir()
		if err != nil {
			return "", fmt.Errorf("failed to get home dir: %w", err)
		}

		dataHome = filepath.Join(home, ".local", "share")
	}

	return filepath.Join(dataHome, ticketsDir), nil
}

// ShortID returns the last 8 characters of a full UUID string.
func ShortID(fullID string) string {
	if len(fullID) < shortIDLen {
		return fullID
	}

	return fullID[len(fullID)-shortIDLen:]
}

// TicketDir returns the filesystem path for a ticket given the base
// data directory and the chain of ancestor short IDs (root first)
// followed by the ticket's own short ID.
func TicketDir(baseDir string, shortIDs ...string) string {
	parts := make([]string, 0, len(shortIDs)+1)
	parts = append(parts, baseDir)
	parts = append(parts, shortIDs...)

	return filepath.Join(parts...)
}

// TicketYAMLPath returns the path to ticket.yaml within a ticket directory.
func TicketYAMLPath(ticketDir string) string {
	return filepath.Join(ticketDir, "ticket.yaml")
}

// NotesPath returns the path to notes.md within a ticket directory.
func NotesPath(ticketDir string) string {
	return filepath.Join(ticketDir, "notes.md")
}

// TrashDir returns the .trash directory under the base data directory.
func TrashDir(baseDir string) string {
	return filepath.Join(baseDir, ".trash")
}

// ShortIDFromPath extracts the short ID from a ticket directory path.
// It expects the last path component to be the short ID directory name.
func ShortIDFromPath(ticketDir string) string {
	return filepath.Base(ticketDir)
}

// ParentShortIDFromPath extracts the parent ticket's short ID from a
// ticket.yaml path. Returns empty string if the ticket is at the root level.
func ParentShortIDFromPath(baseDir, yamlPath string) string {
	ticketDir := filepath.Dir(yamlPath)
	parentDir := filepath.Dir(ticketDir)

	if parentDir == baseDir {
		return ""
	}

	return filepath.Base(parentDir)
}

// IsChildPath returns true if the string looks like a relative child
// ticket path (e.g., "./abcd1234/ticket.yaml").
func IsChildPath(entry string) bool {
	return strings.HasPrefix(entry, "./") && strings.HasSuffix(entry, "/ticket.yaml")
}

// ChildPathFromEntry extracts the child path from a child_tickets entry,
// which may include a description suffix (e.g., "./abcd1234/ticket.yaml - Description").
func ChildPathFromEntry(entry string) string {
	path, _, _ := strings.Cut(entry, " - ")
	return path
}

// ShortIDFromChildPath extracts the short ID from a child ticket path
// like "./abcd1234/ticket.yaml".
func ShortIDFromChildPath(entry string) string {
	// Strip "./" prefix and "/ticket.yaml" suffix
	trimmed := strings.TrimPrefix(entry, "./")
	trimmed = strings.TrimSuffix(trimmed, "/ticket.yaml")

	return trimmed
}

// ChildPath formats a short ID as a relative child ticket path
// suitable for use in ticket.yaml child_tickets entries.
func ChildPath(shortID string) string {
	return fmt.Sprintf("./%s/ticket.yaml", shortID)
}
