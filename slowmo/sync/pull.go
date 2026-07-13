package sync

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	internalreports "git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	slowmoreports "git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// PullClient combines the client interfaces needed for pulling.
type PullClient interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
	client.ReportClient
}

// pullSeen tracks, for a single pull, which short IDs the server returned
// and the on-disk directory (rooted at the data dir) each ticket was written
// to. Both feed the post-write cleanup: shortIDs drives trashing of deleted
// tickets, dirs drives trashing of stale copies of moved tickets.
type pullSeen struct {
	shortIDs map[string]bool
	dirs     map[string]bool
}

// Pull fetches all tickets from the server and writes them to the local
// filesystem as YAML files organized in a hierarchical directory structure.
// If dataDirOverride is non-empty it is used instead of the default XDG path.
func Pull(c PullClient, loc *time.Location, dataDirOverride string) error {
	baseDir, err := ResolveDataDir(dataDirOverride)
	if err != nil {
		return fmt.Errorf("resolving data directory: %w", err)
	}

	if mkErr := os.MkdirAll(baseDir, dirPerm); mkErr != nil {
		return fmt.Errorf("creating data directory: %w", mkErr)
	}

	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	if len(allTickets) == 0 {
		slog.Info("no tickets found")

		return nil
	}

	ticketIDs := make([]string, len(allTickets))
	for i, t := range allTickets {
		ticketIDs[i] = t.GetId()
	}

	timesByTicket, amountsByTicket, err := fetchTimesAndAmounts(c, ticketIDs)
	if err != nil {
		return err
	}

	childrenByParent, rootTickets := indexTickets(allTickets)

	state, err := LoadState(baseDir)
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}

	seen := &pullSeen{
		shortIDs: make(map[string]bool, len(allTickets)),
		dirs:     make(map[string]bool, len(allTickets)),
	}

	if writeErr := writeAllTrees(baseDir, rootTickets, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); writeErr != nil {
		return writeErr
	}

	if err := writePrioritiesPage(baseDir, allTickets, time.Now()); err != nil {
		return err
	}

	return finalizePull(c, baseDir, state, seen, loc, len(allTickets))
}

// writeAllTrees writes each root ticket and its descendants to disk.
func writeAllTrees(
	baseDir string,
	rootTickets []*api.Ticket,
	childrenByParent map[string][]*api.Ticket,
	timesByTicket map[string][]*api.Time,
	amountsByTicket map[string][]*api.Amount,
	state *State,
	seen *pullSeen,
	loc *time.Location,
) error {
	for _, t := range rootTickets {
		if err := writeTicketTree(baseDir, nil, t, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); err != nil {
			return err
		}
	}

	return nil
}

// writePrioritiesPage renders the editable reorder page for the open tickets,
// identifying each by its data-dir-relative ticket path, and writes it to the
// data-dir root. It mirrors the page produced by `slowmo reorder`.
func writePrioritiesPage(baseDir string, allTickets []*api.Ticket, now time.Time) error {
	byID := indexByID(allTickets)

	content := tickets.BuildReorderPage(
		tickets.FilterOpen(allTickets),
		now,
		func(t *api.Ticket) string { return PrioritiesEntryPath(t, byID) },
	)

	if err := os.WriteFile(PrioritiesPath(baseDir), []byte(content), filePerm); err != nil {
		return fmt.Errorf("writing priorities page: %w", err)
	}

	return nil
}

// finalizePull trashes removed tickets, runs reports, and persists sync state.
// Report errors are returned but only after state has been saved so ticket-pull
// progress is never lost.
func finalizePull(c PullClient, baseDir string, state *State, seen *pullSeen, loc *time.Location, ticketCount int) error {
	if err := trashRemovedTickets(baseDir, state, seen.shortIDs); err != nil {
		return fmt.Errorf("cleaning up removed tickets: %w", err)
	}

	if err := trashStaleTicketDirs(baseDir, seen.dirs); err != nil {
		return fmt.Errorf("cleaning up moved tickets: %w", err)
	}

	reportErr := runAndWriteReports(c, baseDir, state, loc)

	state.LastPull = time.Now().UnixNano()

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	if reportErr != nil {
		return reportErr
	}

	slog.Info("pull complete", "tickets", ticketCount)

	return nil
}

// fetchTimesAndAmounts batch-fetches times and amounts for the given ticket IDs
// and indexes them by ticket ID.
//
//nolint:gocritic // unnamedResult: (times, amounts, error) result types are self-evident
func fetchTimesAndAmounts(c PullClient, ticketIDs []string) (map[string][]*api.Time, map[string][]*api.Amount, error) {
	allTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: ticketIDs})
	if err != nil {
		return nil, nil, fmt.Errorf("fetching times: %w", err)
	}

	allAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: ticketIDs})
	if err != nil {
		return nil, nil, fmt.Errorf("fetching amounts: %w", err)
	}

	timesByTicket := make(map[string][]*api.Time)
	for _, t := range allTimes {
		timesByTicket[t.GetTicketId()] = append(timesByTicket[t.GetTicketId()], t)
	}

	amountsByTicket := make(map[string][]*api.Amount)
	for _, a := range allAmounts {
		amountsByTicket[a.GetTicketId()] = append(amountsByTicket[a.GetTicketId()], a)
	}

	return timesByTicket, amountsByTicket, nil
}

// indexTickets groups tickets into parent/child relationships and returns the
// children map plus the root tickets, both sorted for display.
func indexTickets(allTickets []*api.Ticket) (map[string][]*api.Ticket, []*api.Ticket) {
	childrenByParent := make(map[string][]*api.Ticket)

	var rootTickets []*api.Ticket

	for _, t := range allTickets {
		if t.ParentId != nil {
			childrenByParent[t.GetParentId()] = append(childrenByParent[t.GetParentId()], t)
		} else {
			rootTickets = append(rootTickets, t)
		}
	}

	now := time.Now()

	for _, children := range childrenByParent {
		tickets.SortForDisplay(children, now)
	}

	tickets.SortForDisplay(rootTickets, now)

	return childrenByParent, rootTickets
}

// indexByID maps each ticket by its full ID for ancestor lookups.
func indexByID(allTickets []*api.Ticket) map[string]*api.Ticket {
	byID := make(map[string]*api.Ticket, len(allTickets))
	for _, t := range allTickets {
		byID[t.GetId()] = t
	}

	return byID
}

// runAndWriteReports runs the server-side reports and writes them locally.
// Report failures are logged and returned but must not abort a pull whose
// ticket data has already been persisted.
func runAndWriteReports(c PullClient, baseDir string, state *State, loc *time.Location) error {
	executed, err := c.RunReports()
	if err != nil {
		slog.Warn("running reports failed; ticket data still persisted", "error", err)

		return fmt.Errorf("running reports: %w", err)
	}

	if err := writeReports(baseDir, executed, state, loc); err != nil {
		slog.Warn("writing reports failed; ticket data still persisted", "error", err)

		return fmt.Errorf("writing reports: %w", err)
	}

	return nil
}

func writeTicketTree(
	parentDir string,
	parent *api.Ticket,
	t *api.Ticket,
	childrenByParent map[string][]*api.Ticket,
	timesByTicket map[string][]*api.Time,
	amountsByTicket map[string][]*api.Amount,
	state *State,
	seen *pullSeen,
	loc *time.Location,
) error {
	shortID := ShortID(t.GetId())
	seen.shortIDs[shortID] = true

	ticketDir := filepath.Join(parentDir, shortID)
	seen.dirs[ticketDir] = true

	if err := os.MkdirAll(ticketDir, dirPerm); err != nil {
		return fmt.Errorf("creating ticket directory %s: %w", ticketDir, err)
	}

	// Sort children by order for this ticket.
	children := childrenByParent[t.GetId()]

	// Marshal and write ticket.slowmo.yaml.
	data, err := MarshalFileTicket(t, children, timesByTicket[t.GetId()], amountsByTicket[t.GetId()], loc, parent)
	if err != nil {
		return fmt.Errorf("marshaling ticket %s: %w", shortID, err)
	}

	if err := os.WriteFile(TicketYAMLPath(ticketDir), data, filePerm); err != nil {
		return fmt.Errorf("writing ticket.slowmo.yaml for %s: %w", shortID, err)
	}

	// Write notes.slowmo.md.
	if err := os.WriteFile(NotesPath(ticketDir), []byte(t.GetNotes()), filePerm); err != nil {
		return fmt.Errorf("writing notes.slowmo.md for %s: %w", shortID, err)
	}

	// Update state.
	state.SetTicket(shortID, t.GetId(), t.GetUpdatedAt())

	// Recurse into children.
	for _, child := range children {
		if err := writeTicketTree(ticketDir, t, child, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); err != nil {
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

		if err := os.MkdirAll(trashBase, dirPerm); err != nil {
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

// trashStaleTicketDirs moves ticket directories that are not at their
// expected location for this pull into .trash. This catches tickets that
// were re-parented on the server: writeTicketTree writes them at their new
// path, but the copy at the old path would otherwise linger forever, since
// trashRemovedTickets only handles tickets absent from the server entirely.
// Callers must populate expectedDirs from the full server response before
// calling — an empty map trashes every ticket directory. Every expected
// directory's ancestors must themselves be expected, which is what makes it
// safe to skip descending after trashing a directory.
func trashStaleTicketDirs(baseDir string, expectedDirs map[string]bool) error {
	trashBase := TrashDir(baseDir)
	reportsDir := ReportsDir(baseDir)

	walkErr := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // skip unreadable entries and keep searching
		}

		if !d.IsDir() || path == baseDir {
			return nil
		}

		if d.Name() == ".trash" || path == reportsDir {
			return filepath.SkipDir
		}

		if expectedDirs[path] {
			return nil
		}

		// Only trash directories that are actually ticket directories.
		if _, statErr := os.Stat(TicketYAMLPath(path)); statErr != nil {
			return nil //nolint:nilerr // non-ticket dir (no ticket.slowmo.yaml); skip
		}

		moved, moveErr := moveToTrash(trashBase, path, d.Name())
		if moveErr != nil {
			return moveErr
		}

		if moved {
			// The directory no longer exists at this path; don't descend.
			return filepath.SkipDir
		}

		return nil
	})
	if walkErr != nil {
		return fmt.Errorf("walking sync tree for stale directories: %w", walkErr)
	}

	return nil
}

// moveToTrash moves a stale ticket directory at path into trashBase.
// It returns (true, nil) if the move succeeded (caller should skip descending),
// (false, nil) if the rename failed (caller continues walking), or
// (false, err) if the trash directory itself could not be created (caller
// should abort).
func moveToTrash(trashBase, path, name string) (bool, error) {
	if mkErr := os.MkdirAll(trashBase, dirPerm); mkErr != nil {
		return false, fmt.Errorf("creating trash directory: %w", mkErr)
	}

	trashDest := filepath.Join(trashBase, fmt.Sprintf("%s_%d", name, time.Now().UnixNano()))

	if renameErr := os.Rename(path, trashDest); renameErr != nil {
		slog.Warn("failed to move stale ticket directory to trash", "path", path, "error", renameErr)

		return false, nil
	}

	slog.Info("moved stale ticket directory to trash", "path", path)

	return true, nil
}

// writeReports renders each executed report to Markdown under <baseDir>/reports/,
// updates state, and trashes any local report file whose name no longer
// appears in the response.
func writeReports(baseDir string, executed []*api.ExecutedReport, state *State, loc *time.Location) error {
	reportsDir := ReportsDir(baseDir)

	if err := os.MkdirAll(reportsDir, dirPerm); err != nil {
		return fmt.Errorf("creating reports directory: %w", err)
	}

	serverNames := make(map[string]bool, len(executed))

	for _, r := range executed {
		name := r.GetName()

		if err := internalreports.ValidateName(name); err != nil {
			slog.Warn("skipping report with invalid name", "name", name, "error", err)

			continue
		}

		data := slowmoreports.RenderMarkdown(r, loc)

		if err := os.WriteFile(ReportPath(baseDir, name), data, filePerm); err != nil {
			return fmt.Errorf("writing report %s: %w", name, err)
		}

		serverNames[name] = true

		state.SetReport(name, time.Now().UnixNano())
	}

	for name := range state.Reports {
		if serverNames[name] {
			continue
		}

		if err := internalreports.ValidateName(name); err != nil {
			slog.Warn("skipping trash for invalid name in state", "name", name, "error", err)
			state.RemoveReport(name)

			continue
		}

		if err := trashReport(baseDir, name); err != nil {
			slog.Warn("failed to trash removed report", "name", name, "error", err)
		}

		state.RemoveReport(name)
	}

	return nil
}

func trashReport(baseDir, name string) error {
	trashBase := ReportsTrashDir(baseDir)
	if err := os.MkdirAll(trashBase, dirPerm); err != nil {
		return fmt.Errorf("creating trash directory: %w", err)
	}

	src := ReportPath(baseDir, name)
	dst := filepath.Join(trashBase, fmt.Sprintf("%s_%d.md", name, time.Now().UnixNano()))

	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("moving %s to trash: %w", name, err)
	}

	return nil
}

func findTicketDir(baseDir, shortID string) (string, bool) {
	var result string

	walkErr := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // skip unreadable entries and keep searching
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
	if walkErr != nil {
		slog.Warn("walking sync tree to locate ticket", "shortID", shortID, "error", walkErr)
	}

	return result, result != ""
}
