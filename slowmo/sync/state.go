package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// TicketState holds the mapping from a short ID to its full UUID, the
// last-known updated_at timestamp from the server, and the hash of the notes
// last written to notes.slowmo.md from the server. NotesHash is how a pull
// tells unpushed local notes edits apart from a stale copy; it is empty for
// state files written before it existed, which pull treats as "unknown".
type TicketState struct {
	FullID    string `json:"full_id"`
	NotesHash string `json:"notes_hash,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
}

// State is the persistent sync state stored in .state.json.
type State struct {
	Tickets  map[string]TicketState `json:"tickets"`
	Reports  map[string]int64       `json:"reports,omitempty"`
	LastPull int64                  `json:"last_pull"`
}

const stateFileName = ".state.json"

// IsInitialized reports whether the local sync directory has already been set
// up by a prior `sync pull` (i.e. a .state.json file exists). It is used to
// decide whether ticket-mutating commands should auto-refresh the local files:
// users who have never opted into the filesystem workflow are left untouched.
func IsInitialized(dataDirOverride string) (bool, error) {
	baseDir, err := ResolveDataDir(dataDirOverride)
	if err != nil {
		return false, fmt.Errorf("resolving data directory: %w", err)
	}

	path := filepath.Join(baseDir, stateFileName)

	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}

		return false, fmt.Errorf("checking sync state file: %w", err)
	}

	return true, nil
}

// LoadState reads .state.json from the base data directory.
// Returns an empty state if the file does not exist.
func LoadState(baseDir string) (*State, error) {
	path := filepath.Join(baseDir, stateFileName)

	data, err := os.ReadFile(path) //nolint:gosec // path built from the configured sync data dir
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &State{
				Tickets: make(map[string]TicketState),
				Reports: make(map[string]int64),
			}, nil
		}

		return nil, fmt.Errorf("reading state file: %w", err)
	}

	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parsing state file: %w", err)
	}

	if s.Tickets == nil {
		s.Tickets = make(map[string]TicketState)
	}

	if s.Reports == nil {
		s.Reports = make(map[string]int64)
	}

	return &s, nil
}

// Save writes the state to .state.json in the base data directory.
func (s *State) Save(baseDir string) error {
	if err := os.MkdirAll(baseDir, dirPerm); err != nil {
		return fmt.Errorf("creating data directory: %w", err)
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling state: %w", err)
	}

	path := filepath.Join(baseDir, stateFileName)
	if err := os.WriteFile(path, data, filePerm); err != nil {
		return fmt.Errorf("writing state file: %w", err)
	}

	return nil
}

// SetTicket updates the ID and updated_at for a ticket, preserving any
// recorded notes hash. Use it where the notes file is not (re)written.
func (s *State) SetTicket(shortID, fullID string, updatedAt int64) {
	s.Tickets[shortID] = TicketState{
		FullID:    fullID,
		UpdatedAt: updatedAt,
		NotesHash: s.Tickets[shortID].NotesHash,
	}
}

// SetTicketNotes updates the state entry for a ticket, including the hash of
// the server's notes (see hashNotes).
func (s *State) SetTicketNotes(shortID, fullID string, updatedAt int64, notesHash string) {
	s.Tickets[shortID] = TicketState{
		FullID:    fullID,
		UpdatedAt: updatedAt,
		NotesHash: notesHash,
	}
}

// hashNotes returns the hex sha256 of notes content, as stored in
// TicketState.NotesHash.
func hashNotes(notes []byte) string {
	sum := sha256.Sum256(notes)

	return hex.EncodeToString(sum[:])
}

// FullID looks up the full UUID for a short ID. Returns empty string if not found.
func (s *State) FullID(shortID string) string {
	ts, ok := s.Tickets[shortID]
	if !ok {
		return ""
	}

	return ts.FullID
}

// RemoveTicket removes a ticket entry from the state.
func (s *State) RemoveTicket(shortID string) {
	delete(s.Tickets, shortID)
}

// SetReport records that the report file with this name was just written.
func (s *State) SetReport(name string, writtenAt int64) {
	if s.Reports == nil {
		s.Reports = make(map[string]int64)
	}

	s.Reports[name] = writtenAt
}

// RemoveReport removes a report entry from the state.
func (s *State) RemoveReport(name string) {
	delete(s.Reports, name)
}
