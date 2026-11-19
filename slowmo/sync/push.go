package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// Push errors reported when local state is out of sync with the server.
var (
	ErrUnknownTicket          = errors.New("unknown ticket")
	ErrUnknownParentTicket    = errors.New("unknown parent ticket")
	ErrTicketGone             = errors.New("no longer exists on server")
	ErrTicketConflict         = errors.New("has been updated on the server since last pull; run 'slowmo sync pull' first")
	ErrTicketMissingAfterPush = errors.New("not found after push")
)

// PushClient is the client needed for pushing. It is the same as PullClient
// because saving priorities.md ends with a full pull.
type PushClient = PullClient

// Push reads a ticket.slowmo.yaml file, diffs against the server, and pushes changes.
// If dataDirOverride is non-empty it is used instead of the default XDG path.
func Push(ctx context.Context, c PushClient, yamlPath string, loc *time.Location, dataDirOverride string) error {
	absPath, err := filepath.Abs(yamlPath)
	if err != nil {
		return fmt.Errorf("resolving absolute path: %w", err)
	}

	if filepath.Base(absPath) == PrioritiesFileName {
		applyErr := applyPriorities(ctx, c, absPath)
		if applyErr == nil {
			applyErr = refreshAfterPriorities(ctx, c, loc, dataDirOverride)
		}

		writePrioritiesResult(absPath, applyErr)

		return applyErr
	}

	pushErr := doPush(ctx, c, absPath, loc, dataDirOverride)
	if pushErr != nil {
		writeSyncErrors(absPath, pushErr, loc)
	}

	return pushErr
}

// applyPriorities reads the edited priorities page, resolves its ticket paths
// against the live open-ticket set, and applies the reorder. The page uses the
// same sectioned format as `slowmo reorder`.
func applyPriorities(ctx context.Context, c PushClient, path string) error {
	content, err := os.ReadFile(path) //nolint:gosec // path is the user's local priorities page
	if err != nil {
		return fmt.Errorf("reading priorities page: %w", err)
	}

	allTickets, err := c.GetTickets(ctx)
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	byID := indexByID(allTickets)
	open := tickets.FilterOpen(allTickets)

	pathToFull := make(map[string]string, len(open))
	validIDs := make(map[string]bool, len(open))

	for _, t := range open {
		entryPath := PrioritiesEntryPath(t, byID)
		pathToFull[entryPath] = t.GetId()
		validIDs[entryPath] = true
	}

	orders, clearIDs, err := tickets.ParseReorderPage(string(content), validIDs)
	if err != nil {
		return fmt.Errorf("parsing priorities page: %w", err)
	}

	for i := range orders {
		orders[i].TicketID = pathToFull[orders[i].TicketID]
	}

	fullClearIDs := make([]string, len(clearIDs))
	for i, entryPath := range clearIDs {
		fullClearIDs[i] = pathToFull[entryPath]
	}

	if err := c.ReorderTickets(ctx, orders, fullClearIDs); err != nil {
		return fmt.Errorf("reordering tickets: %w", err)
	}

	return nil
}

// refreshAfterPriorities pulls after a successful reorder. The server bumps
// updated_at on every open ticket it reorders, so without a refresh the local
// state and each ticket file's priority are stale and the next ticket push
// reports a conflict. This mirrors the pull that follows `slowmo reorder`.
func refreshAfterPriorities(ctx context.Context, c PushClient, loc *time.Location, dataDirOverride string) error {
	if err := Pull(ctx, c, loc, dataDirOverride); err != nil {
		return fmt.Errorf("priorities applied, but refreshing local files failed (run 'slowmo sync pull'): %w", err)
	}

	return nil
}

// writePrioritiesResult records an apply failure to the sibling error file, or
// removes a stale error file after a successful apply. Both operations are
// best-effort: the priorities push runs silently from Vim.
func writePrioritiesResult(path string, applyErr error) {
	errPath := PrioritiesErrorsPath(filepath.Dir(path))

	if applyErr != nil {
		_ = os.WriteFile(errPath, []byte(applyErr.Error()+"\n"), filePerm) //nolint:errcheck // best-effort error surfacing

		return
	}

	_ = os.Remove(errPath) //nolint:errcheck // best-effort: nothing to clear if absent
}

func doPush(ctx context.Context, c PushClient, absPath string, loc *time.Location, dataDirOverride string) error {
	baseDir, err := ResolveDataDir(dataDirOverride)
	if err != nil {
		return fmt.Errorf("resolving data directory: %w", err)
	}

	ticketDir := filepath.Dir(absPath)
	shortID := ShortIDFromPath(ticketDir)

	state, err := LoadState(baseDir)
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}

	fullID := state.FullID(shortID)
	if fullID == "" {
		return fmt.Errorf("%w %s: run 'slowmo sync pull' first", ErrUnknownTicket, shortID)
	}

	ft, notesContent, err := loadLocalTicket(absPath, ticketDir, loc)
	if err != nil {
		return err
	}

	serverTicket, allTickets, err := checkServerState(ctx, c, fullID, shortID, state)
	if err != nil {
		return err
	}

	parentFullID, err := resolveParentFullID(baseDir, absPath, state)
	if err != nil {
		return err
	}

	updated := FileTicketToAPI(&ft, fullID, parentFullID, loc)
	updated.Notes = string(notesContent)

	// Order is managed via the priorities page / reorder, not the YAML file;
	// carry the server's value so a push doesn't clear it.
	updated.Order = serverTicket.Order

	if _, err = c.UpdateTicket(ctx, updated); err != nil {
		return fmt.Errorf("updating ticket: %w", err)
	}

	slog.InfoContext(ctx, "ticket updated", "id", shortID)

	changedChildIDs, err := pushChildChanges(ctx, c, &ft, fullID, allTickets, state, loc)
	if err != nil {
		return fmt.Errorf("updating children: %w", err)
	}

	if err := pushTimeAndAmountChanges(ctx, c, &ft, fullID, loc); err != nil {
		return err
	}

	return refreshAfterPush(ctx, c, absPath, ticketDir, baseDir, fullID, shortID, changedChildIDs, state, loc)
}

// loadLocalTicket reads and parses the local ticket.slowmo.yaml plus its notes file.
func loadLocalTicket(absPath, ticketDir string, loc *time.Location) (FileTicket, []byte, error) {
	data, err := os.ReadFile(absPath) //nolint:gosec // path derived from the user's local sync tree
	if err != nil {
		return FileTicket{}, nil, fmt.Errorf("reading ticket file: %w", err)
	}

	ft, err := ParseFileTicket(data, loc)
	if err != nil {
		return FileTicket{}, nil, fmt.Errorf("parsing ticket file: %w", err)
	}

	notesPath := filepath.Join(ticketDir, "notes.slowmo.md")

	notesContent, err := os.ReadFile(notesPath) //nolint:gosec // path derived from the user's local sync tree
	if err != nil && !os.IsNotExist(err) {
		return FileTicket{}, nil, fmt.Errorf("reading notes file: %w", err)
	}

	return ft, notesContent, nil
}

// checkServerState fetches all tickets and verifies the target ticket still
// exists and has not been modified on the server since the last pull.
// It returns the matched server ticket alongside the full ticket list.
//
//nolint:gocritic // unnamedResult: (serverTicket, allTickets) result types are self-evident
func checkServerState(ctx context.Context, c PushClient, fullID, shortID string, state *State) (*api.Ticket, []*api.Ticket, error) {
	allTickets, err := c.GetTickets(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("fetching tickets: %w", err)
	}

	var serverTicket *api.Ticket

	for _, t := range allTickets {
		if t.GetId() == fullID {
			serverTicket = t

			break
		}
	}

	if serverTicket == nil {
		return nil, nil, fmt.Errorf("ticket %s %w", shortID, ErrTicketGone)
	}

	storedState, ok := state.Tickets[shortID]
	if ok && serverTicket.GetUpdatedAt() > storedState.UpdatedAt {
		return nil, nil, fmt.Errorf("ticket %s %w", shortID, ErrTicketConflict)
	}

	return serverTicket, allTickets, nil
}

// resolveParentFullID maps the parent directory's short ID to a full ticket ID.
// It returns a nil pointer (and nil error) when the ticket is at the root level.
func resolveParentFullID(baseDir, absPath string, state *State) (*string, error) {
	parentShortID := ParentShortIDFromPath(baseDir, absPath)
	if parentShortID == "" {
		return nil, nil //nolint:nilnil // root-level tickets legitimately have no parent
	}

	pid := state.FullID(parentShortID)
	if pid == "" {
		return nil, fmt.Errorf("%w %s: run 'slowmo sync pull' first", ErrUnknownParentTicket, parentShortID)
	}

	return &pid, nil
}

// refreshAfterPush re-reads the server's canonical state, rewrites the local
// ticket file, materializes any newly created children, and saves sync state.
func refreshAfterPush(
	ctx context.Context,
	c PushClient,
	absPath, ticketDir, baseDir, fullID, shortID string,
	changedChildIDs []string,
	state *State,
	loc *time.Location,
) error {
	refreshed, err := c.GetTickets(ctx)
	if err != nil {
		return fmt.Errorf("re-fetching tickets after push: %w", err)
	}

	refreshedTicket, children := splitRefreshedTickets(refreshed, fullID)
	if refreshedTicket == nil {
		return fmt.Errorf("ticket %s %w", shortID, ErrTicketMissingAfterPush)
	}

	// Resolve the pushed ticket's own parent so the rewritten file records it.
	var parent *api.Ticket
	if refreshedTicket.ParentId != nil {
		parent = indexByID(refreshed)[refreshedTicket.GetParentId()]
	}

	tickets.SortByOrder(children)

	refreshedTimes, err := c.GetTimes(ctx, &api.TimeQuery{TicketIds: []string{fullID}})
	if err != nil {
		return fmt.Errorf("re-fetching times after push: %w", err)
	}

	refreshedAmounts, err := c.GetAmounts(ctx, &api.AmountQuery{TicketIds: []string{fullID}})
	if err != nil {
		return fmt.Errorf("re-fetching amounts after push: %w", err)
	}

	refreshedData, err := MarshalFileTicket(refreshedTicket, children, refreshedTimes, refreshedAmounts, loc, parent)
	if err != nil {
		return fmt.Errorf("marshaling refreshed ticket: %w", err)
	}

	if err := os.WriteFile(absPath, refreshedData, filePerm); err != nil {
		return fmt.Errorf("rewriting ticket file: %w", err)
	}

	if err := writeNewChildFiles(ctx, ticketDir, refreshedTicket, children, state, loc); err != nil {
		return err
	}

	tryRefreshChildFiles(ctx, c, ticketDir, refreshedTicket, children, changedChildIDs, refreshed, state, loc)

	// A non-root push may have closed or renamed a child; regenerate the parent
	// file so its child_tickets list reflects the change. Best-effort: a stale
	// parent is only the pre-existing behavior, so never fail the child's push.
	tryRefreshParentFile(ctx, c, ticketDir, parent, refreshed, state, loc)

	if err := recordPushedTicket(ctx, ticketDir, baseDir, shortID, refreshedTicket, state); err != nil {
		return err
	}

	tryWritePrioritiesPage(ctx, baseDir, refreshed)

	return nil
}

// recordPushedTicket records a pushed ticket in state and saves it. The push
// sent the local notes file, so it is now in sync with the server: record the
// server's notes hash and drop any conflict sidecar, since saving after a
// notes conflict means the user has merged.
func recordPushedTicket(ctx context.Context, ticketDir, baseDir, shortID string, refreshedTicket *api.Ticket, state *State) error {
	state.SetTicketNotes(shortID, refreshedTicket.GetId(), refreshedTicket.GetUpdatedAt(), hashNotes([]byte(refreshedTicket.GetNotes())))

	if err := removeNotesSidecar(ctx, ticketDir); err != nil {
		return err
	}

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	return nil
}

// tryRefreshParentFile runs refreshParentFile as a best-effort step: a failure
// to regenerate the parent file is logged but never fails the child's push,
// since a stale parent is only the pre-existing behavior. parent is nil for
// root tickets, in which case this is a no-op.
func tryRefreshParentFile(
	ctx context.Context,
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) {
	if parent == nil {
		return
	}

	if err := refreshParentFile(ctx, c, ticketDir, parent, refreshed, state, loc); err != nil {
		slog.WarnContext(ctx, "failed to refresh parent ticket file after push",
			"parent", ShortID(parent.GetId()), "error", err)
	}
}

// tryWritePrioritiesPage regenerates the priorities page from the freshly
// fetched ticket list. Best-effort: a stale page is only the pre-existing
// behavior, so a write failure never fails a push that already succeeded
// server-side.
func tryWritePrioritiesPage(ctx context.Context, baseDir string, refreshed []*api.Ticket) {
	if err := writePrioritiesPage(baseDir, refreshed, time.Now()); err != nil {
		slog.WarnContext(ctx, "failed to refresh priorities page after push", "error", err)
	}
}

// refreshParentFile rewrites the parent ticket's ticket.slowmo.yaml from fresh
// server state so that a child just closed or renamed by this push is reflected
// in the parent's child_tickets list. It is best-effort: callers log failures
// rather than failing the child's push. parent must be the pushed ticket's
// parent (nil-checked defensively).
func refreshParentFile(
	ctx context.Context,
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) error {
	if parent == nil {
		return nil
	}

	parentDir := filepath.Dir(ticketDir)
	parentYAML := TicketYAMLPath(parentDir)

	if _, err := os.Stat(parentYAML); err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("stat parent ticket file: %w", err)
	}

	parentID := parent.GetId()

	siblings := tickets.FindChildren(refreshed, parentID)
	tickets.SortByOrder(siblings)

	parentTimes, err := c.GetTimes(ctx, &api.TimeQuery{TicketIds: []string{parentID}})
	if err != nil {
		return fmt.Errorf("re-fetching parent times: %w", err)
	}

	parentAmounts, err := c.GetAmounts(ctx, &api.AmountQuery{TicketIds: []string{parentID}})
	if err != nil {
		return fmt.Errorf("re-fetching parent amounts: %w", err)
	}

	var grandparent *api.Ticket
	if parent.ParentId != nil {
		grandparent = indexByID(refreshed)[parent.GetParentId()]
	}

	data, err := MarshalFileTicket(parent, siblings, parentTimes, parentAmounts, loc, grandparent)
	if err != nil {
		return fmt.Errorf("marshaling parent ticket: %w", err)
	}

	if err := os.WriteFile(parentYAML, data, filePerm); err != nil {
		return fmt.Errorf("rewriting parent ticket file: %w", err)
	}

	state.SetTicket(ShortID(parentID), parentID, parent.GetUpdatedAt())

	return nil
}

// tryRefreshChildFiles rewrites the on-disk ticket.slowmo.yaml of each existing
// child whose priority was changed by this push, from fresh server state. It is
// best-effort: a failure to refresh a child file is logged but never fails the
// parent's push, since a stale child is only the pre-existing behavior.
func tryRefreshChildFiles(
	ctx context.Context,
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	children []*api.Ticket,
	changedChildIDs []string,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) {
	if len(changedChildIDs) == 0 {
		return
	}

	changed := make(map[string]bool, len(changedChildIDs))
	for _, id := range changedChildIDs {
		changed[id] = true
	}

	// children may include closed tickets, but changedChildIDs is derived from
	// open children only (dropStalePriorities/filterOpenAPI), so the guard below
	// skips any closed child.
	for _, child := range children {
		if !changed[child.GetId()] {
			continue
		}

		if err := refreshChildFile(ctx, c, ticketDir, parent, child, refreshed, state, loc); err != nil {
			slog.WarnContext(ctx, "failed to refresh child ticket file after push",
				"child", ShortID(child.GetId()), "error", err)
		}
	}
}

// refreshChildFile rewrites one child's ticket.slowmo.yaml from fresh server
// state so a priority just changed via the parent's child_tickets list is
// reflected in the child's own file. It is the downward mirror of
// refreshParentFile and is best-effort: callers log failures rather than
// failing the parent's push.
func refreshChildFile(
	ctx context.Context,
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	child *api.Ticket,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) error {
	childID := child.GetId()
	childShortID := ShortID(childID)
	childDir := filepath.Join(ticketDir, childShortID)
	childYAML := TicketYAMLPath(childDir)

	if _, err := os.Stat(childYAML); err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("stat child ticket file: %w", err)
	}

	grandchildren := tickets.FindChildren(refreshed, childID)
	tickets.SortByOrder(grandchildren)

	childTimes, err := c.GetTimes(ctx, &api.TimeQuery{TicketIds: []string{childID}})
	if err != nil {
		return fmt.Errorf("re-fetching child times: %w", err)
	}

	childAmounts, err := c.GetAmounts(ctx, &api.AmountQuery{TicketIds: []string{childID}})
	if err != nil {
		return fmt.Errorf("re-fetching child amounts: %w", err)
	}

	data, err := MarshalFileTicket(child, grandchildren, childTimes, childAmounts, loc, parent)
	if err != nil {
		return fmt.Errorf("marshaling child ticket: %w", err)
	}

	if err := os.WriteFile(childYAML, data, filePerm); err != nil {
		return fmt.Errorf("rewriting child ticket file: %w", err)
	}

	state.SetTicket(childShortID, childID, child.GetUpdatedAt())

	return nil
}

// splitRefreshedTickets locates the freshly pushed ticket and collects its
// direct children from the server's response.
//
//nolint:gocritic // unnamedResult: (ticket, children) result types are self-evident
func splitRefreshedTickets(refreshed []*api.Ticket, fullID string) (*api.Ticket, []*api.Ticket) {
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

	return refreshedTicket, children
}

// writeNewChildFiles creates local directories and files for children that were
// newly created on the server during this push, and records them in state.
func writeNewChildFiles(ctx context.Context, ticketDir string, parent *api.Ticket, children []*api.Ticket, state *State, loc *time.Location) error {
	for _, child := range children {
		childShortID := ShortID(child.GetId())
		childDir := filepath.Join(ticketDir, childShortID)

		if _, statErr := os.Stat(childDir); os.IsNotExist(statErr) {
			if err := os.MkdirAll(childDir, dirPerm); err != nil {
				return fmt.Errorf("creating child directory %s: %w", childShortID, err)
			}

			childData, err := MarshalFileTicket(child, nil, nil, nil, loc, parent)
			if err != nil {
				return fmt.Errorf("marshaling new child %s: %w", childShortID, err)
			}

			if err := os.WriteFile(TicketYAMLPath(childDir), childData, filePerm); err != nil {
				return fmt.Errorf("writing child ticket file %s: %w", childShortID, err)
			}

			if err := os.WriteFile(NotesPath(childDir), []byte(child.GetNotes()), filePerm); err != nil {
				return fmt.Errorf("writing child notes file %s: %w", childShortID, err)
			}

			slog.InfoContext(ctx, "created local files for new child", "id", childShortID)

			state.SetTicketNotes(childShortID, child.GetId(), child.GetUpdatedAt(), hashNotes([]byte(child.GetNotes())))

			continue
		}

		state.SetTicket(childShortID, child.GetId(), child.GetUpdatedAt())
	}

	return nil
}

// int64PtrEqual reports whether two nullable int64s hold the same value.
func int64PtrEqual(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// changedPriorityChildIDs returns the full IDs of existing children whose
// desired priority (from the parent's child_tickets entries, after stale ones
// were dropped) differs from the server's current value. These are the children
// whose own ticket.slowmo.yaml must be rewritten after the push.
func changedPriorityChildIDs(priorities map[string]*int64, childByID map[string]*api.Ticket) []string {
	var changed []string

	for fullID, desired := range priorities {
		child, ok := childByID[fullID]
		if ok && !int64PtrEqual(desired, child.Priority) {
			changed = append(changed, fullID)
		}
	}

	return changed
}

func pushChildChanges(ctx context.Context, c PushClient, ft *FileTicket, ticketID string, allTickets []*api.Ticket, state *State, _ *time.Location) ([]string, error) {
	// allChildren includes closed children so that path entries referencing a
	// child closed since the last pull still resolve to a real description.
	// existingChildren (open only) is what BuildOrderedItems matches against, so
	// closed children do not participate in the ordering step.
	allServerChildren := tickets.FindChildren(allTickets, ticketID)
	allChildren := tickets.APIChildrenToInfo(allServerChildren)
	serverChildren := filterOpenAPI(allServerChildren)
	existingChildren := tickets.APIChildrenToInfo(serverChildren)

	entries, priorities := buildChildEntries(ctx, ft, allChildren, state)

	// Compute ordering and identify new children.
	items, newDescs := tickets.BuildOrderedItems(entries, existingChildren)
	results := tickets.CalculateOrderValues(items)

	// Apply order and priority changes to existing children.
	childByID := make(map[string]*api.Ticket, len(serverChildren))
	for _, ch := range serverChildren {
		childByID[ch.GetId()] = ch
	}

	dropStalePriorities(ctx, priorities, childByID, state)

	changed := changedPriorityChildIDs(priorities, childByID)

	if err := tickets.ApplyOrderUpdates(ctx, c, results, childByID, priorities); err != nil {
		return nil, fmt.Errorf("updating child order: %w", err)
	}

	// Create new child tickets with computed order values.
	for i, r := range results {
		entry, isNew := newDescs[i]
		if !isNew {
			continue
		}

		order := r.NewOrder
		desc, priority := ParseNewChildEntry(entry)

		t := &api.Ticket{
			Description: desc,
			ParentId:    &ticketID,
			Order:       &order,
			Priority:    priority,
		}

		if _, err := c.CreateTicket(ctx, t); err != nil {
			return nil, fmt.Errorf("creating child ticket %q: %w", desc, err)
		}

		slog.InfoContext(ctx, "created child ticket", "description", desc)
	}

	return changed, nil
}

// buildChildEntries converts child_tickets entries into the "shortID: description"
// format that BuildOrderedItems expects, and collects the desired priority per
// child full ID parsed from each path entry (nil = the p<N> segment was absent,
// meaning clear). File-path entries (e.g.
// "./abcd1234/ticket.slowmo.yaml - p2 - Do something") are resolved to their
// server description; plain-text entries are kept as-is (new child
// descriptions, parsed by ParseNewChildEntry at creation time).
//
//nolint:gocritic // unnamedResult: (entries, priorities) result types are self-evident
func buildChildEntries(ctx context.Context, ft *FileTicket, allChildren []tickets.ChildInfo, state *State) ([]string, map[string]*int64) {
	entries := make([]string, 0, len(ft.ChildTickets))
	priorities := make(map[string]*int64)

	for _, entry := range ft.ChildTickets {
		path := ChildPathFromEntry(entry)
		if !IsChildPath(path) {
			entries = append(entries, entry)

			continue
		}

		childShortID := ShortIDFromChildPath(path)

		childFullID := state.FullID(childShortID)
		if childFullID == "" {
			slog.WarnContext(ctx, "unknown child ticket, skipping", "shortID", childShortID)

			continue
		}

		priorities[childFullID] = ChildEntryPriority(entry)
		entries = append(entries, fmt.Sprintf("%s: %s", childShortID, childDescription(allChildren, childFullID)))
	}

	return entries, priorities
}

// dropStalePriorities removes priority changes for children whose server
// updated_at has moved since the last pull. The parent-level conflict check
// cannot catch these: a child's priority change does not bump the parent's
// updated_at, so a stale parent file could silently revert a priority set via
// the child's own file, priorities.md, or MCP. Skipped changes are applied on
// the next pull-then-push cycle.
func dropStalePriorities(ctx context.Context, priorities map[string]*int64, childByID map[string]*api.Ticket, state *State) {
	for fullID := range priorities {
		shortID := ShortID(fullID)

		child, ok := childByID[fullID]
		if !ok {
			delete(priorities, fullID)

			continue
		}

		st, ok := state.Tickets[shortID]
		if ok && child.GetUpdatedAt() > st.UpdatedAt {
			slog.WarnContext(ctx, "child updated on server since last pull; skipping priority change; run 'slowmo sync pull' then push again", "shortID", shortID)
			delete(priorities, fullID)
		}
	}
}

func childDescription(allChildren []tickets.ChildInfo, childFullID string) string {
	for _, c := range allChildren {
		if c.ID == childFullID {
			return c.Description
		}
	}

	return ""
}

func filterOpenAPI(all []*api.Ticket) []*api.Ticket {
	open := make([]*api.Ticket, 0, len(all))
	for _, t := range all {
		if t.ClosedAt == nil {
			open = append(open, t)
		}
	}

	return open
}

func pushTimeAndAmountChanges(ctx context.Context, c PushClient, ft *FileTicket, ticketID string, loc *time.Location) error {
	// Fetch current times and amounts from server.
	serverTimes, err := c.GetTimes(ctx, &api.TimeQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching times: %w", err)
	}

	serverAmounts, err := c.GetAmounts(ctx, &api.AmountQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching amounts: %w", err)
	}

	// Convert server data to internal types.
	origTimes := apiTimesToInternal(serverTimes)
	origAmounts := apiAmountsToInternal(serverAmounts)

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
		if err := tickets.SubmitTimeUpdates(ctx, c, td); err != nil {
			return fmt.Errorf("submitting time updates: %w", err)
		}

		slog.InfoContext(ctx, "time entries updated",
			"created", len(td.Creates),
			"updated", len(td.Updates),
			"deleted", len(td.Deletes))
	}

	ad := tickets.DiffAmounts(origAmounts, newAmounts)

	hasAmountChanges := len(ad.Creates)+len(ad.Updates)+len(ad.Deletes) > 0
	if hasAmountChanges {
		if err := tickets.SubmitAmountUpdates(ctx, c, ad); err != nil {
			return fmt.Errorf("submitting amount updates: %w", err)
		}

		slog.InfoContext(ctx, "amount entries updated",
			"created", len(ad.Creates),
			"updated", len(ad.Updates),
			"deleted", len(ad.Deletes))
	}

	return nil
}

// writeSyncErrors reads the ticket YAML file, sets the sync_errors field, and
// writes it back. The existing last_synced value is preserved since the sync
// failed. Best-effort: errors here are silently ignored.
func writeSyncErrors(yamlPath string, pushErr error, _ *time.Location) {
	data, err := os.ReadFile(yamlPath) //nolint:gosec // path derived from the user's local sync tree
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
	enc.SetIndent(yamlIndent)

	if err := enc.Encode(ft); err != nil {
		return
	}

	notesData, notesErr := os.ReadFile(NotesPath(filepath.Dir(yamlPath)))
	if notesErr != nil {
		notesData = nil // best-effort: unreadable notes just omit the preview
	}

	refreshed := insertNotesPreview(buf.Bytes(), notesPreviewLines(string(notesData)))

	_ = os.WriteFile(yamlPath, refreshed, filePerm) //nolint:errcheck // best-effort: recording sync errors is non-critical
}
