package sync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// TicketState holds the mapping from a short ID to its full UUID and
// the last-known updated_at timestamp from the server.
type TicketState struct {
	FullID    string `json:"full_id"`
	UpdatedAt int64  `json:"updated_at"`
}

// State is the persistent sync state stored in .state.json.
type State struct {
	Tickets  map[string]TicketState `json:"tickets"`
	LastPull int64                  `json:"last_pull"`
}

const stateFileName = ".state.json"

// LoadState reads .state.json from the base data directory.
// Returns an empty state if the file does not exist.
func LoadState(baseDir string) (*State, error) {
	path := filepath.Join(baseDir, stateFileName)

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &State{Tickets: make(map[string]TicketState)}, nil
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

	return &s, nil
}

// Save writes the state to .state.json in the base data directory.
func (s *State) Save(baseDir string) error {
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return fmt.Errorf("creating data directory: %w", err)
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling state: %w", err)
	}

	path := filepath.Join(baseDir, stateFileName)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("writing state file: %w", err)
	}

	return nil
}

// SetTicket updates the state entry for a ticket.
func (s *State) SetTicket(shortID, fullID string, updatedAt int64) {
	s.Tickets[shortID] = TicketState{
		FullID:    fullID,
		UpdatedAt: updatedAt,
	}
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
