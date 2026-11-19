// Package sync provides filesystem-based ticket synchronization between
// a local XDG data directory and the slowmonster gRPC server.
package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

const (
	ticketsDir    = "slowmo/tickets"
	reportsSubdir = "reports"
	shortIDLen    = 8

	// PrioritiesFileName is the editable reorder page written at the data-dir root.
	PrioritiesFileName = "priorities.md"

	// prioritiesErrorsFileName holds the last apply error for the priorities page.
	prioritiesErrorsFileName = "priorities.errors.md"

	// dirPerm and filePerm are the permissions used for the local sync tree.
	dirPerm  os.FileMode = 0o700
	filePerm os.FileMode = 0o600
)

// ResolveDataDir returns override if non-empty, otherwise falls back to DataDir.
func ResolveDataDir(override string) (string, error) {
	if override != "" {
		return expandHome(override)
	}

	return DataDir()
}

// DataDir returns the base tickets directory under XDG_DATA_HOME.
// Defaults to ~/.local/share/slowmo/tickets/.
func DataDir() (string, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home dir: %w", err)
		}

		dataHome = filepath.Join(home, ".local", "share")
	}

	return filepath.Join(dataHome, ticketsDir), nil
}

func expandHome(path string) (string, error) {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home dir: %w", err)
		}

		return home, nil
	}

	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home dir: %w", err)
		}

		return filepath.Join(home, path[2:]), nil
	}

	return path, nil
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

// TicketYAMLPath returns the path to ticket.slowmo.yaml within a ticket directory.
func TicketYAMLPath(ticketDir string) string {
	return filepath.Join(ticketDir, "ticket.slowmo.yaml")
}

// NotesPath returns the path to notes.slowmo.md within a ticket directory.
func NotesPath(ticketDir string) string {
	return filepath.Join(ticketDir, "notes.slowmo.md")
}

// NotesServerPath returns the path to notes.slowmo.server.md within a ticket
// directory. A pull writes the server's notes there, instead of over
// notes.slowmo.md, when the local notes have unpushed edits.
func NotesServerPath(ticketDir string) string {
	return filepath.Join(ticketDir, "notes.slowmo.server.md")
}

// ReportsDir returns the directory holding generated report Markdown files.
// It sits at <baseDir>/reports/, parallel to the tickets tree.
func ReportsDir(baseDir string) string {
	return filepath.Join(baseDir, reportsSubdir)
}

// ReportPath returns the path to a single report's Markdown file.
func ReportPath(baseDir, name string) string {
	return filepath.Join(ReportsDir(baseDir), name+".md")
}

// ReportsTrashDir returns the trash directory for removed report files.
func ReportsTrashDir(baseDir string) string {
	return filepath.Join(ReportsDir(baseDir), ".trash")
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
// ticket.slowmo.yaml path. Returns empty string if the ticket is at the root level.
func ParentShortIDFromPath(baseDir, yamlPath string) string {
	ticketDir := filepath.Dir(yamlPath)
	parentDir := filepath.Dir(ticketDir)

	if parentDir == baseDir {
		return ""
	}

	return filepath.Base(parentDir)
}

// IsChildPath returns true if the string looks like a relative child
// ticket path (e.g., "./abcd1234/ticket.slowmo.yaml").
func IsChildPath(entry string) bool {
	return strings.HasPrefix(entry, "./") && strings.HasSuffix(entry, "/ticket.slowmo.yaml")
}

// ChildPathFromEntry extracts the child path from a child_tickets entry,
// which may include a description suffix (e.g., "./abcd1234/ticket.slowmo.yaml - Description").
func ChildPathFromEntry(entry string) string {
	path, _, _ := strings.Cut(entry, " - ")

	return path
}

// ShortIDFromChildPath extracts the short ID from a child ticket path
// like "./abcd1234/ticket.slowmo.yaml".
func ShortIDFromChildPath(entry string) string {
	// Strip "./" prefix and "/ticket.slowmo.yaml" suffix
	trimmed := strings.TrimPrefix(entry, "./")
	trimmed = strings.TrimSuffix(trimmed, "/ticket.slowmo.yaml")

	return trimmed
}

// ChildPath formats a short ID as a relative child ticket path
// suitable for use in ticket.slowmo.yaml child_tickets entries.
func ChildPath(shortID string) string {
	return fmt.Sprintf("./%s/ticket.slowmo.yaml", shortID)
}

// childEntryPriorityRe matches the "p<N> - " priority prefix used by
// child_tickets entries, both on plain-text new-child lines and after the
// path segment of existing-child lines.
var childEntryPriorityRe = regexp.MustCompile(`^p(\d+) - `)

// ParseNewChildEntry splits an optional "p<N> - " priority prefix off a
// plain-text child_tickets entry (a new child to create). It returns the
// description and the priority, or the whole entry and nil when no prefix is
// present. A description that genuinely starts with "p2 - " is
// indistinguishable from the priority syntax and is parsed as one (accepted
// edge case; see the 2026-08-02 design spec).
//
//nolint:gocritic // unnamedResult: (description, priority) result types are self-evident
func ParseNewChildEntry(entry string) (string, *int64) {
	m := childEntryPriorityRe.FindStringSubmatch(entry)
	if m == nil {
		return entry, nil
	}

	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return entry, nil
	}

	return entry[len(m[0]):], &n
}

// ChildEntryPriority extracts the optional p<N> segment from a path-format
// child_tickets entry ("./<id>/ticket.slowmo.yaml[ - p<N>] - <description>").
// It returns nil when the segment is absent, which on push means the child's
// priority should be cleared.
func ChildEntryPriority(entry string) *int64 {
	_, rest, found := strings.Cut(entry, " - ")
	if !found {
		return nil
	}

	_, priority := ParseNewChildEntry(rest)

	return priority
}

// ParentPath is the relative path from a ticket directory to its parent's
// ticket.slowmo.yaml. Because children are stored one level below their parent,
// this is always the fixed "../ticket.slowmo.yaml".
func ParentPath() string {
	return "../ticket.slowmo.yaml"
}

// PrioritiesEntryPath returns the data-dir-relative path that identifies a
// ticket on a line of the priorities page. It points at the ticket's
// ticket.slowmo.yaml, prefixed by the chain of ancestor short IDs (root first)
// so nested tickets resolve to their on-disk location, e.g.
// "./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml". byID maps full ticket IDs to
// tickets so ancestors can be walked.
func PrioritiesEntryPath(t *api.Ticket, byID map[string]*api.Ticket) string {
	return ChildPath(strings.Join(ancestorShortIDs(t, byID), "/"))
}

// ancestorShortIDs returns the short IDs from the root ancestor down to t
// (inclusive), in root-first order. It guards against cycles in the parent
// chain so a malformed server response cannot loop forever.
func ancestorShortIDs(t *api.Ticket, byID map[string]*api.Ticket) []string {
	chain := make([]string, 0)

	seen := make(map[string]bool)

	for cur := t; cur != nil && !seen[cur.GetId()]; {
		seen[cur.GetId()] = true
		chain = append(chain, ShortID(cur.GetId()))

		if cur.ParentId == nil {
			break
		}

		cur = byID[cur.GetParentId()]
	}

	// Reverse to root-first order.
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}

	return chain
}

// PrioritiesPath returns the path to the editable priorities page at the
// data-dir root.
func PrioritiesPath(baseDir string) string {
	return filepath.Join(baseDir, PrioritiesFileName)
}

// PrioritiesErrorsPath returns the path to the sibling file that records the
// most recent failure to apply the priorities page.
func PrioritiesErrorsPath(baseDir string) string {
	return filepath.Join(baseDir, prioritiesErrorsFileName)
}
