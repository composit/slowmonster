package sync

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// PullClient combines the client interfaces needed for pulling.
type PullClient interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
}

// Pull fetches all tickets from the server and writes them to the local
// filesystem as YAML files organized in a hierarchical directory structure.
// If dataDirOverride is non-empty it is used instead of the default XDG path.
func Pull(c PullClient, loc *time.Location, dataDirOverride string) error {
	baseDir, err := ResolveDataDir(dataDirOverride)
	if err != nil {
		return fmt.Errorf("resolving data directory: %w", err)
	}

	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return fmt.Errorf("creating data directory: %w", err)
	}

	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	if len(allTickets) == 0 {
		slog.Info("no tickets found")
		return nil
	}

	// Fetch all times and amounts in batch.
	ticketIDs := make([]string, len(allTickets))
	for i, t := range allTickets {
		ticketIDs[i] = t.GetId()
	}

	allTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: ticketIDs})
	if err != nil {
		return fmt.Errorf("fetching times: %w", err)
	}

	allAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: ticketIDs})
	if err != nil {
		return fmt.Errorf("fetching amounts: %w", err)
	}

	// Index times and amounts by ticket ID.
	timesByTicket := make(map[string][]*api.Time)
	for _, t := range allTimes {
		timesByTicket[t.GetTicketId()] = append(timesByTicket[t.GetTicketId()], t)
	}

	amountsByTicket := make(map[string][]*api.Amount)
	for _, a := range allAmounts {
		amountsByTicket[a.GetTicketId()] = append(amountsByTicket[a.GetTicketId()], a)
	}

	// Index tickets by ID and find parent/child relationships.
	ticketByID := make(map[string]*api.Ticket, len(allTickets))
	childrenByParent := make(map[string][]*api.Ticket)

	var rootTickets []*api.Ticket

	for _, t := range allTickets {
		ticketByID[t.GetId()] = t

		if t.ParentId != nil {
			childrenByParent[*t.ParentId] = append(childrenByParent[*t.ParentId], t)
		} else {
			rootTickets = append(rootTickets, t)
		}
	}

	// Sort children by order within each parent.
	for _, children := range childrenByParent {
		sortByOrder(children)
	}

	sortByOrder(rootTickets)

	// Load existing state.
	state, err := LoadState(baseDir)
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}

	// Track which short IDs are present in the server response.
	serverShortIDs := make(map[string]bool, len(allTickets))

	// Write the ticket tree recursively.
	for _, t := range rootTickets {
		if err := writeTicketTree(baseDir, baseDir, t, childrenByParent, timesByTicket, amountsByTicket, state, serverShortIDs, loc); err != nil {
			return err
		}
	}

	// Move removed tickets to trash.
	if err := trashRemovedTickets(baseDir, state, serverShortIDs); err != nil {
		return fmt.Errorf("cleaning up removed tickets: %w", err)
	}

	// Save state.
	state.LastPull = time.Now().UnixNano()

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	slog.Info("pull complete", "tickets", len(allTickets))

	return nil
}

func writeTicketTree(
	baseDir, parentDir string,
	t *api.Ticket,
	childrenByParent map[string][]*api.Ticket,
	timesByTicket map[string][]*api.Time,
	amountsByTicket map[string][]*api.Amount,
	state *State,
	serverShortIDs map[string]bool,
	loc *time.Location,
) error {
	shortID := ShortID(t.GetId())
	serverShortIDs[shortID] = true

	ticketDir := filepath.Join(parentDir, shortID)

	if err := os.MkdirAll(ticketDir, 0o700); err != nil {
		return fmt.Errorf("creating ticket directory %s: %w", ticketDir, err)
	}

	// Sort children by order for this ticket.
	children := childrenByParent[t.GetId()]

	// Marshal and write ticket.slowmo.yaml.
	data, err := MarshalFileTicket(t, children, timesByTicket[t.GetId()], amountsByTicket[t.GetId()], loc)
	if err != nil {
		return fmt.Errorf("marshaling ticket %s: %w", shortID, err)
	}

	if err := os.WriteFile(TicketYAMLPath(ticketDir), data, 0o600); err != nil {
		return fmt.Errorf("writing ticket.slowmo.yaml for %s: %w", shortID, err)
	}

	// Write notes.slowmo.md.
	if err := os.WriteFile(NotesPath(ticketDir), []byte(t.GetNotes()), 0o600); err != nil {
		return fmt.Errorf("writing notes.slowmo.md for %s: %w", shortID, err)
	}

	// Update state.
	state.SetTicket(shortID, t.GetId(), t.GetUpdatedAt())

	// Recurse into children.
	for _, child := range children {
		if err := writeTicketTree(baseDir, ticketDir, child, childrenByParent, timesByTicket, amountsByTicket, state, serverShortIDs, loc); err != nil {
			return err
		}
	}

	return nil
}

func trashRemovedTickets(baseDir string, state *State, serverShortIDs map[string]bool) error {
	for shortID := range state.Tickets {
		if serverShortIDs[shortID] {
			continue
		}

		// Find and move the directory to trash.
		// We need to search for it since we don't track the full path in state.
		trashBase := TrashDir(baseDir)

		if err := os.MkdirAll(trashBase, 0o700); err != nil {
			return fmt.Errorf("creating trash directory: %w", err)
		}

		// Move to trash with timestamp to avoid collisions.
		trashDest := filepath.Join(trashBase, fmt.Sprintf("%s_%d", shortID, time.Now().UnixNano()))

		// Try to find the ticket directory by walking the tree.
		srcPath, found := findTicketDir(baseDir, shortID)
		if found {
			if err := os.Rename(srcPath, trashDest); err != nil {
				slog.Warn("failed to move removed ticket to trash", "shortID", shortID, "error", err)
			} else {
				slog.Info("moved removed ticket to trash", "shortID", shortID)
			}
		}

		state.RemoveTicket(shortID)
	}

	return nil
}

func findTicketDir(baseDir, shortID string) (string, bool) {
	var result string

	_ = filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		if d.IsDir() && d.Name() == shortID && path != filepath.Join(baseDir, ".trash") {
			result = path

			return filepath.SkipAll
		}

		// Don't descend into .trash.
		if d.IsDir() && d.Name() == ".trash" {
			return filepath.SkipDir
		}

		return nil
	})

	return result, result != ""
}

func sortByOrder(tickets []*api.Ticket) {
	sort.Slice(tickets, func(i, j int) bool {
		oi, oj := tickets[i].Order, tickets[j].Order

		switch {
		case oi != nil && oj != nil:
			return *oi < *oj
		case oi != nil:
			return true
		case oj != nil:
			return false
		default:
			return tickets[i].GetId() < tickets[j].GetId()
		}
	})
}
