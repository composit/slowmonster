package sync

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// PushClient combines the client interfaces needed for pushing.
type PushClient interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
}

// Push reads a ticket.slowmo.yaml file, diffs against the server, and pushes changes.
// If dataDirOverride is non-empty it is used instead of the default XDG path.
func Push(c PushClient, yamlPath string, loc *time.Location, dataDirOverride string) error {
	absPath, err := filepath.Abs(yamlPath)
	if err != nil {
		return fmt.Errorf("resolving absolute path: %w", err)
	}

	pushErr := doPush(c, absPath, loc, dataDirOverride)
	if pushErr != nil {
		writeSyncErrors(absPath, pushErr, loc)
	}

	return pushErr
}

func doPush(c PushClient, absPath string, loc *time.Location, dataDirOverride string) error {
	baseDir, err := ResolveDataDir(dataDirOverride)
	if err != nil {
		return fmt.Errorf("resolving data directory: %w", err)
	}

	// Extract short ID from path.
	ticketDir := filepath.Dir(absPath)
	shortID := ShortIDFromPath(ticketDir)

	// Load state.
	state, err := LoadState(baseDir)
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}

	fullID := state.FullID(shortID)
	if fullID == "" {
		return fmt.Errorf("unknown ticket %s: run 'slowmo sync pull' first", shortID)
	}

	// Read and parse the local ticket.slowmo.yaml.
	data, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("reading ticket file: %w", err)
	}

	ft, err := ParseFileTicket(data, loc)
	if err != nil {
		return fmt.Errorf("parsing ticket file: %w", err)
	}

	// Read notes.slowmo.md content.
	notesPath := filepath.Join(ticketDir, "notes.slowmo.md")

	notesContent, err := os.ReadFile(notesPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading notes file: %w", err)
	}

	// Fetch current ticket from server for conflict check and diffing.
	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	var serverTicket *api.Ticket

	for _, t := range allTickets {
		if t.GetId() == fullID {
			serverTicket = t

			break
		}
	}

	if serverTicket == nil {
		return fmt.Errorf("ticket %s no longer exists on server", shortID)
	}

	// Conflict check.
	storedState, ok := state.Tickets[shortID]
	if ok && serverTicket.GetUpdatedAt() > storedState.UpdatedAt {
		return fmt.Errorf("ticket %s has been updated on the server since last pull; run 'slowmo sync pull' first", shortID)
	}

	// Resolve parent ID from directory structure.
	parentShortID := ParentShortIDFromPath(baseDir, absPath)

	var parentFullID *string

	if parentShortID != "" {
		pid := state.FullID(parentShortID)
		if pid == "" {
			return fmt.Errorf("unknown parent ticket %s: run 'slowmo sync pull' first", parentShortID)
		}

		parentFullID = &pid
	}

	// Build API ticket from local state.
	updated := FileTicketToAPI(&ft, fullID, parentFullID, loc)
	updated.Notes = string(notesContent)

	// Update the ticket.
	if err := c.UpdateTicket(updated); err != nil {
		return fmt.Errorf("updating ticket: %w", err)
	}

	slog.Info("ticket updated", "id", shortID)

	// Handle child ticket ordering and creation.
	if err := pushChildChanges(c, &ft, fullID, allTickets, state, loc); err != nil {
		return fmt.Errorf("updating children: %w", err)
	}

	// Handle time and amount changes.
	if err := pushTimeAndAmountChanges(c, &ft, fullID, loc); err != nil {
		return err
	}

	// Refresh local files from server to reflect changes (e.g. new child IDs,
	// server-assigned times/amounts IDs).
	refreshed, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("re-fetching tickets after push: %w", err)
	}

	var refreshedTicket *api.Ticket

	var children []*api.Ticket

	for _, t := range refreshed {
		if t.GetId() == fullID {
			refreshedTicket = t
		}

		if t.ParentId != nil && t.GetParentId() == fullID {
			children = append(children, t)
		}
	}

	if refreshedTicket == nil {
		return fmt.Errorf("ticket %s not found after push", shortID)
	}

	tickets.SortByOrder(children)

	// Fetch updated times and amounts for the ticket.
	refreshedTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: []string{fullID}})
	if err != nil {
		return fmt.Errorf("re-fetching times after push: %w", err)
	}

	refreshedAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: []string{fullID}})
	if err != nil {
		return fmt.Errorf("re-fetching amounts after push: %w", err)
	}

	// Rewrite the ticket file with server-canonical data.
	refreshedData, err := MarshalFileTicket(refreshedTicket, children, refreshedTimes, refreshedAmounts, loc)
	if err != nil {
		return fmt.Errorf("marshaling refreshed ticket: %w", err)
	}

	if err := os.WriteFile(absPath, refreshedData, 0o600); err != nil {
		return fmt.Errorf("rewriting ticket file: %w", err)
	}

	// Create local directories and files for newly created children.
	for _, child := range children {
		childShortID := ShortID(child.GetId())
		childDir := filepath.Join(ticketDir, childShortID)

		if _, statErr := os.Stat(childDir); os.IsNotExist(statErr) {
			if err := os.MkdirAll(childDir, 0o700); err != nil {
				return fmt.Errorf("creating child directory %s: %w", childShortID, err)
			}

			childData, err := MarshalFileTicket(child, nil, nil, nil, loc)
			if err != nil {
				return fmt.Errorf("marshaling new child %s: %w", childShortID, err)
			}

			if err := os.WriteFile(TicketYAMLPath(childDir), childData, 0o600); err != nil {
				return fmt.Errorf("writing child ticket file %s: %w", childShortID, err)
			}

			if err := os.WriteFile(NotesPath(childDir), []byte(child.GetNotes()), 0o600); err != nil {
				return fmt.Errorf("writing child notes file %s: %w", childShortID, err)
			}

			slog.Info("created local files for new child", "id", childShortID)
		}

		state.SetTicket(childShortID, child.GetId(), child.GetUpdatedAt())
	}

	state.SetTicket(shortID, fullID, refreshedTicket.GetUpdatedAt())

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	return nil
}

func pushChildChanges(c PushClient, ft *FileTicket, ticketID string, allTickets []*api.Ticket, state *State, loc *time.Location) error {
	// allChildren includes closed children so that path entries referencing a
	// child closed since the last pull still resolve to a real description.
	// existingChildren (open only) is what BuildOrderedItems matches against, so
	// closed children do not participate in the ordering step.
	allServerChildren := tickets.FindChildren(allTickets, ticketID)
	allChildren := tickets.APIChildrenToInfo(allServerChildren)
	serverChildren := filterOpenAPI(allServerChildren)
	existingChildren := tickets.APIChildrenToInfo(serverChildren)

	// Convert child_tickets entries to the "shortID: description" format that
	// BuildOrderedItems expects.  File-path entries (e.g.
	// "./abcd1234/ticket.slowmo.yaml - Do something") are converted; plain-text
	// entries are kept as-is (new child descriptions).
	entries := make([]string, 0, len(ft.ChildTickets))

	for _, entry := range ft.ChildTickets {
		path := ChildPathFromEntry(entry)
		if IsChildPath(path) {
			childShortID := ShortIDFromChildPath(path)
			childFullID := state.FullID(childShortID)

			if childFullID == "" {
				slog.Warn("unknown child ticket, skipping", "shortID", childShortID)

				continue
			}

			var desc string

			for _, c := range allChildren {
				if c.ID == childFullID {
					desc = c.Description

					break
				}
			}

			entries = append(entries, fmt.Sprintf("%s: %s", childShortID, desc))
		} else {
			entries = append(entries, entry)
		}
	}

	// Compute ordering and identify new children.
	items, newDescs := tickets.BuildOrderedItems(entries, existingChildren)
	results := tickets.CalculateOrderValues(items)

	// Apply order changes to existing children.
	childByID := make(map[string]*api.Ticket, len(serverChildren))
	for _, ch := range serverChildren {
		childByID[ch.GetId()] = ch
	}

	if err := tickets.ApplyOrderUpdates(c, results, childByID); err != nil {
		return fmt.Errorf("updating child order: %w", err)
	}

	// Create new child tickets with computed order values.
	for i, r := range results {
		desc, isNew := newDescs[i]
		if !isNew {
			continue
		}

		order := r.NewOrder

		t := &api.Ticket{
			Description: desc,
			ParentId:    &ticketID,
			Order:       &order,
		}

		if err := c.CreateTicket(t); err != nil {
			return fmt.Errorf("creating child ticket %q: %w", desc, err)
		}

		slog.Info("created child ticket", "description", desc)
	}

	return nil
}

func filterOpenAPI(tickets []*api.Ticket) []*api.Ticket {
	open := make([]*api.Ticket, 0, len(tickets))
	for _, t := range tickets {
		if t.ClosedAt == nil {
			open = append(open, t)
		}
	}

	return open
}

func pushTimeAndAmountChanges(c PushClient, ft *FileTicket, ticketID string, loc *time.Location) error {
	// Fetch current times and amounts from server.
	serverTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching times: %w", err)
	}

	serverAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching amounts: %w", err)
	}

	// Convert server data to internal types.
	origTimes := make([]tickets.Time, 0, len(serverTimes))
	for _, t := range serverTimes {
		origTimes = append(origTimes, tickets.AToTime(t))
	}

	origAmounts := make([]tickets.Amount, 0, len(serverAmounts))
	for _, a := range serverAmounts {
		origAmounts = append(origAmounts, tickets.AToAmount(a))
	}

	// Convert local editable entries to internal types.
	newTimes, err := tickets.ConvertEditableTimes(ft.Times, ticketID, loc)
	if err != nil {
		return fmt.Errorf("parsing times: %w", err)
	}

	newAmounts, err := tickets.ConvertEditableAmounts(ft.Amounts, ticketID, loc)
	if err != nil {
		return fmt.Errorf("parsing amounts: %w", err)
	}

	// Diff and submit.
	td := tickets.DiffTimes(origTimes, newTimes)

	hasTimeChanges := len(td.Creates)+len(td.Updates)+len(td.Deletes) > 0
	if hasTimeChanges {
		if err := tickets.SubmitTimeUpdates(c, td); err != nil {
			return fmt.Errorf("submitting time updates: %w", err)
		}

		slog.Info("time entries updated",
			"created", len(td.Creates),
			"updated", len(td.Updates),
			"deleted", len(td.Deletes))
	}

	ad := tickets.DiffAmounts(origAmounts, newAmounts)

	hasAmountChanges := len(ad.Creates)+len(ad.Updates)+len(ad.Deletes) > 0
	if hasAmountChanges {
		if err := tickets.SubmitAmountUpdates(c, ad); err != nil {
			return fmt.Errorf("submitting amount updates: %w", err)
		}

		slog.Info("amount entries updated",
			"created", len(ad.Creates),
			"updated", len(ad.Updates),
			"deleted", len(ad.Deletes))
	}

	return nil
}

// writeSyncErrors reads the ticket YAML file, sets the sync_errors field, and
// writes it back. The existing last_synced value is preserved since the sync
// failed. Best-effort: errors here are silently ignored.
func writeSyncErrors(yamlPath string, pushErr error, loc *time.Location) {
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		return
	}

	cleaned := stripCommentLines(data)

	var ft FileTicket
	if err := yaml.Unmarshal(cleaned, &ft); err != nil {
		return
	}

	ft.SyncErrors = []string{pushErr.Error()}

	var buf bytes.Buffer

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)

	if err := enc.Encode(ft); err != nil {
		return
	}

	_ = os.WriteFile(yamlPath, buf.Bytes(), 0o600)
}
