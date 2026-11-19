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

	"git.sr.ht/~mr_mattr/slowmonster/api"
	internalreports "git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	slowmoreports "git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// ErrNotesConflict is recorded in a ticket's sync_errors when a pull finds
// unpushed local notes edits that differ from the server's notes. The local
// file is kept and the server's version is written beside it.
var ErrNotesConflict = errors.New("local notes have unpushed edits; server version saved to notes.slowmo.server.md — merge and save")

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
func Pull(ctx context.Context, c PullClient, loc *time.Location, dataDirOverride string) error {
	baseDir, err := ResolveDataDir(dataDirOverride)
	if err != nil {
		return fmt.Errorf("resolving data directory: %w", err)
	}

	if mkErr := os.MkdirAll(baseDir, dirPerm); mkErr != nil {
		return fmt.Errorf("creating data directory: %w", mkErr)
	}

	allTickets, err := c.GetTickets(ctx)
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	if len(allTickets) == 0 {
		slog.InfoContext(ctx, "no tickets found")

		return nil
	}

	ticketIDs := make([]string, len(allTickets))
	for i, t := range allTickets {
		ticketIDs[i] = t.GetId()
	}

	timesByTicket, amountsByTicket, err := fetchTimesAndAmounts(ctx, c, ticketIDs)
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

	if writeErr := writeAllTrees(ctx, baseDir, rootTickets, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); writeErr != nil {
		return writeErr
	}

	if err := writePrioritiesPage(baseDir, allTickets, time.Now()); err != nil {
		return err
	}

	return finalizePull(ctx, c, baseDir, state, seen, loc, len(allTickets))
}

// writeAllTrees writes each root ticket and its descendants to disk.
func writeAllTrees(
	ctx context.Context,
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
		if err := writeTicketTree(ctx, baseDir, nil, t, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); err != nil {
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
func finalizePull(ctx context.Context, c PullClient, baseDir string, state *State, seen *pullSeen, loc *time.Location, ticketCount int) error {
	if err := trashRemovedTickets(ctx, baseDir, state, seen.shortIDs); err != nil {
		return fmt.Errorf("cleaning up removed tickets: %w", err)
	}

	if err := trashStaleTicketDirs(ctx, baseDir, seen.dirs); err != nil {
		return fmt.Errorf("cleaning up moved tickets: %w", err)
	}

	reportErr := runAndWriteReports(ctx, c, baseDir, state, loc)

	state.LastPull = time.Now().UnixNano()

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	if reportErr != nil {
		return reportErr
	}

	slog.InfoContext(ctx, "pull complete", "tickets", ticketCount)

	return nil
}

// fetchTimesAndAmounts batch-fetches times and amounts for the given ticket IDs
// and indexes them by ticket ID.
//
//nolint:gocritic // unnamedResult: (times, amounts, error) result types are self-evident
func fetchTimesAndAmounts(ctx context.Context, c PullClient, ticketIDs []string) (map[string][]*api.Time, map[string][]*api.Amount, error) {
	allTimes, err := c.GetTimes(ctx, &api.TimeQuery{TicketIds: ticketIDs})
	if err != nil {
		return nil, nil, fmt.Errorf("fetching times: %w", err)
	}

	allAmounts, err := c.GetAmounts(ctx, &api.AmountQuery{TicketIds: ticketIDs})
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
func runAndWriteReports(ctx context.Context, c PullClient, baseDir string, state *State, loc *time.Location) error {
	executed, err := c.RunReports(ctx)
	if err != nil {
		slog.WarnContext(ctx, "running reports failed; ticket data still persisted", "error", err)

		return fmt.Errorf("running reports: %w", err)
	}

	if err := writeReports(ctx, baseDir, executed, state, loc); err != nil {
		slog.WarnContext(ctx, "writing reports failed; ticket data still persisted", "error", err)

		return fmt.Errorf("writing reports: %w", err)
	}

	return nil
}

func writeTicketTree(
	ctx context.Context,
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

	// Write notes.slowmo.md, unless it holds unpushed local edits.
	conflict, notesHash, notesErr := writeNotesSafely(ctx, ticketDir, []byte(t.GetNotes()), state.Tickets[shortID].NotesHash)
	if notesErr != nil {
		return fmt.Errorf("writing notes for %s: %w", shortID, notesErr)
	}

	if conflict {
		writeSyncErrors(TicketYAMLPath(ticketDir), fmt.Errorf("ticket %s: %w", shortID, ErrNotesConflict), loc)
	}

	// Update state.
	state.SetTicketNotes(shortID, t.GetId(), t.GetUpdatedAt(), notesHash)

	// Recurse into children.
	for _, child := range children {
		if err := writeTicketTree(ctx, ticketDir, t, child, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); err != nil {
			return err
		}
	}

	return nil
}

// writeNotesSafely writes the server's notes to the ticket's notes.slowmo.md
// without clobbering unpushed local edits. recordedHash is the hash of the
// notes last written from the server (empty if unknown). The local file is
// overwritten only when it is missing, already matches the server, or still
// matches recordedHash. Otherwise the local file is kept, the server's notes
// are written to notes.slowmo.server.md, and conflict is true. newHash is
// always the hash of serverNotes, so an unmerged local file still counts as
// edited on the next pull.
//
//nolint:nonamedreturns // named results document the (conflict, newHash) pair
func writeNotesSafely(ctx context.Context, ticketDir string, serverNotes []byte, recordedHash string) (conflict bool, newHash string, err error) {
	newHash = hashNotes(serverNotes)
	notesPath := NotesPath(ticketDir)

	local, exists, err := readLocalNotes(ctx, notesPath)
	if err != nil {
		return false, "", err
	}

	if exists && hasUnpushedNotes(local, serverNotes, recordedHash) {
		if writeErr := os.WriteFile(NotesServerPath(ticketDir), serverNotes, filePerm); writeErr != nil {
			return false, "", fmt.Errorf("writing notes.slowmo.server.md: %w", writeErr)
		}

		slog.WarnContext(ctx, "local notes have unpushed edits; kept local file and saved server version beside it",
			"path", notesPath, "server_path", NotesServerPath(ticketDir))

		return true, newHash, nil
	}

	if !exists || !bytes.Equal(local, serverNotes) {
		if writeErr := os.WriteFile(notesPath, serverNotes, filePerm); writeErr != nil {
			return false, "", fmt.Errorf("writing notes.slowmo.md: %w", writeErr)
		}
	}

	if rmErr := removeNotesSidecar(ctx, ticketDir); rmErr != nil {
		return false, "", rmErr
	}

	return false, newHash, nil
}

// readLocalNotes reads a notes file, reporting exists=false (and no error)
// when it is absent.
//
//nolint:nonamedreturns // named results document the (content, exists) pair
func readLocalNotes(_ context.Context, path string) (content []byte, exists bool, err error) {
	content, err = os.ReadFile(path) //nolint:gosec // path derived from the user's local sync tree
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("reading notes.slowmo.md: %w", err)
	}

	return content, true, nil
}

// hasUnpushedNotes reports whether existing local notes hold edits that would
// be lost by overwriting them with serverNotes: they differ from the server
// and either no hash was recorded or they no longer match it.
func hasUnpushedNotes(local, serverNotes []byte, recordedHash string) bool {
	if bytes.Equal(local, serverNotes) {
		return false
	}

	return recordedHash == "" || hashNotes(local) != recordedHash
}

// removeNotesSidecar deletes a ticket's notes.slowmo.server.md, if present.
func removeNotesSidecar(_ context.Context, ticketDir string) error {
	if err := os.Remove(NotesServerPath(ticketDir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing notes.slowmo.server.md: %w", err)
	}

	return nil
}

func trashRemovedTickets(ctx context.Context, baseDir string, state *State, serverShortIDs map[string]bool) error {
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
		srcPath, found := findTicketDir(ctx, baseDir, shortID)
		if found {
			if err := os.Rename(srcPath, trashDest); err != nil {
				slog.WarnContext(ctx, "failed to move removed ticket to trash", "shortID", shortID, "error", err)
			} else {
				slog.InfoContext(ctx, "moved removed ticket to trash", "shortID", shortID)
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
func trashStaleTicketDirs(ctx context.Context, baseDir string, expectedDirs map[string]bool) error {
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

		return moveToTrash(ctx, trashBase, path, d.Name())
	})
	if walkErr != nil {
		return fmt.Errorf("walking sync tree for stale directories: %w", walkErr)
	}

	return nil
}

// moveToTrash moves a stale ticket directory at path into trashBase and
// returns the value the enclosing WalkDir callback should return:
// filepath.SkipDir when the move succeeded (the directory no longer exists
// at path, so there is nothing to descend into), nil when the rename failed
// (the walk continues and the move is retried on the next pull), or a real
// error when the trash directory itself could not be created.
func moveToTrash(ctx context.Context, trashBase, path, name string) error {
	if mkErr := os.MkdirAll(trashBase, dirPerm); mkErr != nil {
		return fmt.Errorf("creating trash directory: %w", mkErr)
	}

	trashDest := filepath.Join(trashBase, fmt.Sprintf("%s_%d", name, time.Now().UnixNano()))

	if renameErr := os.Rename(path, trashDest); renameErr != nil {
		slog.WarnContext(ctx, "failed to move stale ticket directory to trash", "path", path, "error", renameErr)

		return nil
	}

	slog.InfoContext(ctx, "moved stale ticket directory to trash", "path", path)

	return filepath.SkipDir
}

// writeReports renders each executed report to Markdown under <baseDir>/reports/,
// updates state, and trashes any local report file whose name no longer
// appears in the response.
func writeReports(ctx context.Context, baseDir string, executed []*api.ExecutedReport, state *State, loc *time.Location) error {
	reportsDir := ReportsDir(baseDir)

	if err := os.MkdirAll(reportsDir, dirPerm); err != nil {
		return fmt.Errorf("creating reports directory: %w", err)
	}

	serverNames := make(map[string]bool, len(executed))

	for _, r := range executed {
		name := r.GetName()

		if err := internalreports.ValidateName(name); err != nil {
			slog.WarnContext(ctx, "skipping report with invalid name", "name", name, "error", err)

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
			slog.WarnContext(ctx, "skipping trash for invalid name in state", "name", name, "error", err)
			state.RemoveReport(name)

			continue
		}

		if err := trashReport(baseDir, name); err != nil {
			slog.WarnContext(ctx, "failed to trash removed report", "name", name, "error", err)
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

func findTicketDir(ctx context.Context, baseDir, shortID string) (string, bool) {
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
		slog.WarnContext(ctx, "walking sync tree to locate ticket", "shortID", shortID, "error", walkErr)
	}

	return result, result != ""
}
