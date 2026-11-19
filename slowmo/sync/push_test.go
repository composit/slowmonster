package sync //nolint:testpackage // tests need access to package internals

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// Shared ticket UUIDs whose last 8 chars are the short IDs used in priorities tests.
const (
	fullIDA = "00000000-0000-0000-0000-0000aaaaaaaa"
	fullIDB = "00000000-0000-0000-0000-0000bbbbbbbb"

	// childChangesParentID / childChangesChildID are the UUIDs used across the
	// TestPushChildChanges* group (short IDs "00000001" and "22316514").
	childChangesParentID = "019632ab-0000-7000-8000-000000000001"
	childChangesChildID  = "019632ab-0000-7000-8000-000022316514"
)

// rootTicketYAML is a minimal on-disk ticket file for a root ticket named "root".
const rootTicketYAML = "slowmo: true\ndescription: root\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"

// errBoom is the static push error used by writeSyncErrors tests.
var errBoom = errors.New("boom")

type mockPushClient struct {
	created []*api.Ticket
	updated []*api.Ticket
	tickets []*api.Ticket

	reorderedOrders []client.TicketOrder
	clearedIDs      []string
}

func (m *mockPushClient) GetTickets(_ context.Context) ([]*api.Ticket, error) { return m.tickets, nil }

func (m *mockPushClient) CreateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	m.created = append(m.created, t)

	return t, nil
}

func (m *mockPushClient) UpdateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	m.updated = append(m.updated, t)

	for i, existing := range m.tickets {
		if existing.GetId() == t.GetId() {
			m.tickets[i] = t
		}
	}

	return t, nil
}
func (m *mockPushClient) DeleteTicket(context.Context, *api.Ticket) error { return nil }
func (m *mockPushClient) ReorderTickets(_ context.Context, orders []client.TicketOrder, clearIDs []string) error {
	m.reorderedOrders = orders
	m.clearedIDs = clearIDs

	// Mirror the server: every reordered or cleared row gets its priority and
	// order rewritten, and the set_updated_at trigger bumps updated_at.
	byID := indexByID(m.tickets)

	for _, o := range orders {
		t := byID[o.TicketID]
		if t == nil {
			continue
		}

		priority := o.Priority
		order := float64(o.Order)
		t.Priority = &priority
		t.Order = &order
		t.UpdatedAt++
	}

	for _, id := range clearIDs {
		t := byID[id]
		if t == nil {
			continue
		}

		t.Priority = nil
		t.Order = nil
		t.UpdatedAt++
	}

	return nil
}

func (m *mockPushClient) GetTimes(context.Context, *api.TimeQuery) ([]*api.Time, error) {
	return nil, nil
}
func (m *mockPushClient) CreateTime(context.Context, *api.Time) error { return nil }
func (m *mockPushClient) UpdateTime(context.Context, *api.Time) error { return nil }
func (m *mockPushClient) DeleteTime(context.Context, *api.Time) error { return nil }

func (m *mockPushClient) GetAmounts(context.Context, *api.AmountQuery) ([]*api.Amount, error) {
	return nil, nil
}
func (m *mockPushClient) CreateAmount(context.Context, *api.Amount) error { return nil }
func (m *mockPushClient) UpdateAmount(context.Context, *api.Amount) error { return nil }
func (m *mockPushClient) DeleteAmount(context.Context, *api.Amount) error { return nil }

func (m *mockPushClient) CreateReport(context.Context, string, []*api.ReportEntry) (*api.Report, error) {
	return nil, nil //nolint:nilnil // mock: no report and no error is the point
}
func (m *mockPushClient) ListReports(context.Context) ([]*api.Report, error) { return nil, nil }
func (m *mockPushClient) DeleteReport(context.Context, string) error         { return nil }
func (m *mockPushClient) RunReports(context.Context) ([]*api.ExecutedReport, error) {
	return nil, nil
}

// TestPushChildChangesClosedChildNotResurrected reproduces the ghost-ticket bug:
// when a parent's child_tickets references a child that has been closed on the
// server since the last pull, pushing the parent must not create a brand-new
// ticket whose description is the closed child's short ID.
func TestPushChildChangesClosedChildNotResurrected(t *testing.T) {
	t.Parallel()

	parentID := childChangesParentID
	closedID := "019632ab-0000-7000-8000-00005a232911" // short ID 5a232911
	openID := childChangesChildID                      // short ID 22316514

	closedAt := int64(1000)
	openOrder := float64(1)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{
			Id:          closedID,
			Description: "closed child real description",
			ParentId:    &parentID,
			ClosedAt:    &closedAt,
		},
		{
			Id:          openID,
			Description: "open child",
			ParentId:    &parentID,
			Order:       &openOrder,
		},
	}

	state := &State{Tickets: map[string]TicketState{
		"5a232911": {FullID: closedID},
		"22316514": {FullID: openID},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./5a232911/ticket.slowmo.yaml - closed child real description",
			"./22316514/ticket.slowmo.yaml - open child",
		},
	}

	c := &mockPushClient{}

	if _, err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges returned error: %v", err)
	}

	if len(c.created) != 0 {
		t.Errorf("expected no tickets to be created, got %d: %+v", len(c.created), c.created)
	}
}

func TestApplyPrioritiesMapsShortToFull(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullA := fullIDA
	fullB := fullIDB

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	page := "# Priority 1\n./bbbbbbbb/ticket.slowmo.yaml: Second\n./aaaaaaaa/ticket.slowmo.yaml: First\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(t.Context(), c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	want := []client.TicketOrder{
		{TicketID: fullB, Priority: 1, Order: 1},
		{TicketID: fullA, Priority: 1, Order: 2},
	}

	if len(c.reorderedOrders) != len(want) {
		t.Fatalf("got %d orders, want %d", len(c.reorderedOrders), len(want))
	}

	for i, o := range c.reorderedOrders {
		if o != want[i] {
			t.Errorf("order %d: got %+v, want %+v", i, o, want[i])
		}
	}
}

func TestApplyPrioritiesResolvesNestedTicketPath(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullParent := fullIDA
	fullChild := fullIDB

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullParent, Description: "Parent"},
		{Id: fullChild, Description: "Child", ParentId: &fullParent},
	}}

	// The child is identified by its full on-disk path under the parent.
	page := "# Priority 1\n./aaaaaaaa/bbbbbbbb/ticket.slowmo.yaml: Child\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(t.Context(), c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	want := []client.TicketOrder{{TicketID: fullChild, Priority: 1, Order: 1}}
	if !slices.Equal(c.reorderedOrders, want) {
		t.Errorf("orders: got %+v, want %+v", c.reorderedOrders, want)
	}
}

func TestApplyPrioritiesRemapsClearIDsToFull(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullA := fullIDA
	fullB := fullIDB

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	// Only aaaaaaaa is prioritized; bbbbbbbb is omitted so it flows into clearIDs.
	page := "# Priority 1\n./aaaaaaaa/ticket.slowmo.yaml: First\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(t.Context(), c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	wantOrders := []client.TicketOrder{
		{TicketID: fullA, Priority: 1, Order: 1},
	}

	if !slices.Equal(c.reorderedOrders, wantOrders) {
		t.Errorf("orders: got %+v, want %+v", c.reorderedOrders, wantOrders)
	}

	// clearedIDs must hold the FULL ID, proving the short->full remap on the clear path.
	wantClear := []string{fullB}

	if !slices.Equal(c.clearedIDs, wantClear) {
		t.Errorf("clearIDs: got %+v, want %+v (full IDs, not short)", c.clearedIDs, wantClear)
	}
}

func TestApplyPrioritiesWritesErrorFileOnUnknownID(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullIDA, Description: "First"},
	}}

	page := "# Priority 1\nzzzzzzzz: Bogus\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	err := Push(t.Context(), c, path, time.UTC, baseDir)
	if err == nil {
		t.Fatal("expected error for unknown short ID")
	}

	if _, statErr := os.Stat(PrioritiesErrorsPath(baseDir)); statErr != nil {
		t.Errorf("expected priorities.errors.md to be written: %v", statErr)
	}

	// A subsequent successful apply must remove the error file.
	good := "# Priority 1\n./aaaaaaaa/ticket.slowmo.yaml: First\n"
	if writeErr := os.WriteFile(path, []byte(good), 0o600); writeErr != nil {
		t.Fatalf("rewrite page: %v", writeErr)
	}

	if pushErr := Push(t.Context(), c, path, time.UTC, baseDir); pushErr != nil {
		t.Fatalf("Push (good): %v", pushErr)
	}

	if _, statErr := os.Stat(PrioritiesErrorsPath(baseDir)); !os.IsNotExist(statErr) {
		t.Errorf("expected priorities.errors.md removed; stat err=%v", statErr)
	}
}

// TestPushTicketAfterPrioritiesDoesNotConflict reproduces the false conflict
// after saving priorities.md: the reorder bumps updated_at on every open ticket,
// so unless the save refreshes local files and state, the next ticket push
// fails with ErrTicketConflict.
func TestPushTicketAfterPrioritiesDoesNotConflict(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	priorityA := int64(2)
	priorityB := int64(1)

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullIDA, Description: "First", Priority: &priorityA, UpdatedAt: 1},
		{Id: fullIDB, Description: "Second", Priority: &priorityB, UpdatedAt: 1},
	}}

	if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
		t.Fatalf("Pull: %v", err)
	}

	// Move First from priority 2 into priority 1.
	page := "# Priority 1\n./aaaaaaaa/ticket.slowmo.yaml: First\n./bbbbbbbb/ticket.slowmo.yaml: Second\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(t.Context(), c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push priorities: %v", err)
	}

	yamlPath := TicketYAMLPath(TicketDir(baseDir, "aaaaaaaa"))
	data := assertRefreshedAfterPriorities(t, baseDir, yamlPath)

	edited := strings.Replace(data, "description: First", "description: First edited", 1)
	if writeErr := os.WriteFile(yamlPath, []byte(edited), filePerm); writeErr != nil {
		t.Fatalf("write ticket file: %v", writeErr)
	}

	if pushErr := Push(t.Context(), c, yamlPath, time.UTC, baseDir); pushErr != nil {
		t.Fatalf("Push ticket after priorities: %v", pushErr)
	}

	if len(c.updated) != 1 {
		t.Fatalf("got %d ticket updates, want 1", len(c.updated))
	}

	if got := c.updated[0]; got.GetDescription() != "First edited" || got.GetPriority() != 1 {
		t.Errorf("update: got description %q priority %d, want %q priority 1",
			got.GetDescription(), got.GetPriority(), "First edited")
	}
}

// assertRefreshedAfterPriorities checks that a priorities push left no error
// file and refreshed ticket aaaaaaaa's state and file to the reordered server
// values (updated_at 2, priority 1). It returns the refreshed file contents.
func assertRefreshedAfterPriorities(t *testing.T, baseDir, yamlPath string) string {
	t.Helper()

	if _, err := os.Stat(PrioritiesErrorsPath(baseDir)); !os.IsNotExist(err) {
		t.Errorf("expected no priorities.errors.md; stat err=%v", err)
	}

	state, err := LoadState(baseDir)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}

	if got := state.Tickets["aaaaaaaa"].UpdatedAt; got != 2 {
		t.Errorf("state updated_at for aaaaaaaa: got %d, want 2", got)
	}

	data, err := os.ReadFile(yamlPath) //nolint:gosec // path built from test temp dir
	if err != nil {
		t.Fatalf("read ticket file: %v", err)
	}

	if !strings.Contains(string(data), "priority: 1\n") {
		t.Errorf("ticket file not refreshed with new priority:\n%s", data)
	}

	return string(data)
}

func TestPushClosedChildRefreshesParent(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-000000000001"
	childID := "019632ab-0000-7000-8000-000022316514"
	parentShort := ShortID(parentID) // "00000001"
	childShort := ShortID(childID)   // "22316514"

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	if err := os.MkdirAll(childDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{Id: childID, Description: "child", ParentId: &parentID, Order: &childOrder}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	// Parent file currently lists the (open) child.
	parentData, marshalErr := MarshalFileTicket(parent, []*api.Ticket{child}, nil, nil, time.UTC, nil)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}

	if err := os.WriteFile(TicketYAMLPath(parentDir), parentData, filePerm); err != nil {
		t.Fatal(err)
	}

	// Child file being pushed, now closed.
	childYAML := "slowmo: true\ndescription: child\nclosed_at: NOW\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(childDir), []byte(childYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(childDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, readErr := os.ReadFile(TicketYAMLPath(parentDir))
	if readErr != nil {
		t.Fatal(readErr)
	}

	if strings.Contains(string(got), childShort) {
		t.Errorf("parent file still lists closed child %s:\n%s", childShort, got)
	}

	assertParentStatePersisted(t, baseDir, parentShort, parentID)
}

func TestPushRenamedChildRelabelsParent(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-000000000002"
	childID := "019632ab-0000-7000-8000-000033316514"
	parentShort := ShortID(parentID)
	childShort := ShortID(childID)

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	if err := os.MkdirAll(childDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{Id: childID, Description: "old name", ParentId: &parentID, Order: &childOrder}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	parentData, marshalErr := MarshalFileTicket(parent, []*api.Ticket{child}, nil, nil, time.UTC, nil)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}

	if err := os.WriteFile(TicketYAMLPath(parentDir), parentData, filePerm); err != nil {
		t.Fatal(err)
	}

	childYAML := "slowmo: true\ndescription: new name\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(childDir), []byte(childYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(childDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, readErr := os.ReadFile(TicketYAMLPath(parentDir))
	if readErr != nil {
		t.Fatal(readErr)
	}

	if !lineContainsBoth(string(got), childShort, "new name") {
		t.Errorf("parent child_tickets did not relabel child %s to %q:\n%s", childShort, "new name", got)
	}

	assertParentStatePersisted(t, baseDir, parentShort, parentID)
}

// lineContainsBoth reports whether any single line of text contains both
// substrings, so a child_tickets entry can be checked for label + short ID
// together rather than anywhere in the file.
func lineContainsBoth(text, a, b string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, a) && strings.Contains(line, b) {
			return true
		}
	}

	return false
}

// assertParentStatePersisted reloads sync state from disk and fails if the
// parent short ID no longer maps to its full ID (i.e. refreshParentFile did not
// persist the parent's state entry).
func assertParentStatePersisted(t *testing.T, baseDir, parentShort, parentID string) {
	t.Helper()

	reloaded, err := LoadState(baseDir)
	if err != nil {
		t.Fatal(err)
	}

	if got := reloaded.FullID(parentShort); got != parentID {
		t.Errorf("parent state not persisted: FullID(%q) = %q, want %q", parentShort, got, parentID)
	}
}

func TestPushRootTicketWritesNoParentFile(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-000000000009"
	rootShort := ShortID(rootID)
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	root := &api.Ticket{Id: rootID, Description: "root"}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	rootYAML := rootTicketYAML
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	if _, err := os.Stat(TicketYAMLPath(baseDir)); !os.IsNotExist(err) {
		t.Errorf("root push created a stray parent file at %s (err=%v)", TicketYAMLPath(baseDir), err)
	}
}

func TestPushTicketRefreshesPrioritiesPage(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-00000000000a"
	rootShort := ShortID(rootID) // "0000000a"
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	root := &api.Ticket{Id: rootID, Description: "root"}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	// The pushed yaml assigns priority 2; the refreshed server state must be
	// reflected in a regenerated priorities page.
	rootYAML := "slowmo: true\ndescription: root\npriority: 2\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, readErr := os.ReadFile(PrioritiesPath(baseDir))
	if readErr != nil {
		t.Fatalf("priorities page not regenerated after push: %v", readErr)
	}

	page := string(got)
	if !strings.Contains(page, "# Priority 2") {
		t.Errorf("page missing '# Priority 2' section:\n%s", page)
	}

	wantLine := "./" + rootShort + "/ticket.slowmo.yaml: root"
	if !strings.Contains(page, wantLine) {
		t.Errorf("page missing entry %q:\n%s", wantLine, page)
	}
}

func TestPushSucceedsWhenPrioritiesPageWriteFails(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-00000000000b"
	rootShort := ShortID(rootID)
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	// A directory at the priorities.md path makes the page write fail.
	if err := os.MkdirAll(PrioritiesPath(baseDir), dirPerm); err != nil {
		t.Fatal(err)
	}

	root := &api.Ticket{Id: rootID, Description: "root"}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	rootYAML := rootTicketYAML
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("push must succeed even when the priorities page cannot be written: %v", err)
	}
}

// TestPushPreservesServerOrder verifies that a push does not clear the
// server-managed Order field on the ticket being pushed. Order is set via the
// priorities page / reorder flow, not via the YAML file, so the push must
// carry the server's current value forward rather than sending nil.
func TestPushPreservesServerOrder(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-00000000000c"
	rootShort := ShortID(rootID)
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	order := float64(2.5)
	root := &api.Ticket{Id: rootID, Description: "root", Order: &order}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	rootYAML := rootTicketYAML
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	if len(c.updated) == 0 {
		t.Fatal("expected UpdateTicket to be called")
	}

	got := c.updated[0]
	if got.Order == nil {
		t.Fatal("expected Order to be non-nil; push clobbered the server-managed Order field")
	}

	if got.GetOrder() != 2.5 {
		t.Errorf("Order = %v, want 2.5", got.GetOrder())
	}
}

// TestPushStillClearsEmptiedFields verifies that an empty start_time in the
// YAML deliberately clears the server's StartTime value. The YAML file is the
// source of truth for user-editable fields; only server-managed fields like
// Order are carried over from the server.
func TestPushStillClearsEmptiedFields(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-00000000000d"
	rootShort := ShortID(rootID)
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	startTime := int64(1_000_000_000)
	root := &api.Ticket{Id: rootID, Description: "root", StartTime: &startTime}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	// start_time is deliberately empty in the YAML — the user cleared it.
	rootYAML := "slowmo: true\ndescription: root\nstart_time: \"\"\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	if len(c.updated) == 0 {
		t.Fatal("expected UpdateTicket to be called")
	}

	got := c.updated[0]
	if got.StartTime != nil {
		t.Errorf("StartTime = %v, want nil; an empty start_time in the YAML must clear the server value", got.GetStartTime())
	}
}

// TestPushChildChangesCreatesChildWithPriority: a plain-text entry with a
// "p<N> - " prefix creates the child with that priority and the prefix
// stripped from the description.
func TestPushChildChangesCreatesChildWithPriority(t *testing.T) {
	t.Parallel()

	allTickets := []*api.Ticket{{Id: childChangesParentID, Description: "parent"}}
	state := &State{Tickets: map[string]TicketState{}}

	ft := &FileTicket{
		ChildTickets: []string{
			"p2 - write the quarterly report",
			"buy milk",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if _, err := pushChildChanges(t.Context(), c, ft, childChangesParentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.created) != 2 {
		t.Fatalf("got %d created tickets, want 2", len(c.created))
	}

	first := c.created[0]
	if first.GetDescription() != "write the quarterly report" {
		t.Errorf("description: got %q, want %q (prefix stripped)", first.GetDescription(), "write the quarterly report")
	}

	if first.Priority == nil || first.GetPriority() != 2 {
		t.Errorf("priority: got %v, want 2", first.Priority)
	}

	second := c.created[1]
	if second.GetDescription() != "buy milk" {
		t.Errorf("description: got %q, want %q", second.GetDescription(), "buy milk")
	}

	if second.Priority != nil {
		t.Errorf("priority: got %d, want nil", second.GetPriority())
	}
}

// TestPushChildChangesUpdatesExistingChildPriority: editing the p<N> segment
// of a path-format entry updates that child's priority on the server.
func TestPushChildChangesUpdatesExistingChildPriority(t *testing.T) {
	t.Parallel()

	order := float64(1)
	oldPriority := int64(3)
	updatedAt := int64(100)

	parentID := childChangesParentID
	childID := childChangesChildID // short ID 22316514

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &oldPriority, UpdatedAt: updatedAt},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: updatedAt},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - p1 - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if _, err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.updated))
	}

	if got := c.updated[0]; got.Priority == nil || got.GetPriority() != 1 {
		t.Errorf("priority: got %v, want 1", got.Priority)
	}
}

// TestPushChildChangesClearsPriorityWhenSegmentRemoved: a path entry present
// without a p<N> segment clears the child's priority.
func TestPushChildChangesClearsPriorityWhenSegmentRemoved(t *testing.T) {
	t.Parallel()

	parentID := childChangesParentID
	childID := childChangesChildID

	order := float64(1)
	oldPriority := int64(3)
	updatedAt := int64(100)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &oldPriority, UpdatedAt: updatedAt},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: updatedAt},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if _, err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.updated))
	}

	if got := c.updated[0]; got.Priority != nil {
		t.Errorf("priority: got %d, want nil (cleared)", got.GetPriority())
	}
}

// TestPushChildChangesRoundTripIsNoOp: pushing entries exactly as marshaled
// (path - p<N> - description, in server order) sends no child RPCs at all.
func TestPushChildChangesRoundTripIsNoOp(t *testing.T) {
	t.Parallel()

	parentID := childChangesParentID
	childID := childChangesChildID

	order := float64(1)
	priority := int64(3)
	updatedAt := int64(100)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &priority, UpdatedAt: updatedAt},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: updatedAt},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - p3 - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if _, err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 0 || len(c.created) != 0 {
		t.Errorf("round-trip must be a no-op: %d updates, %d creates", len(c.updated), len(c.created))
	}
}

// TestPushChildChangesSkipsStalePriority: when the child moved on the server
// since the last pull, its priority change is skipped (the stale parent file
// must not revert a priority set via the child file, priorities.md, or MCP).
func TestPushChildChangesSkipsStalePriority(t *testing.T) {
	t.Parallel()

	parentID := childChangesParentID
	childID := childChangesChildID

	order := float64(1)
	serverPriority := int64(5)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		// Server updated_at (200) is newer than the state's record (100).
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &serverPriority, UpdatedAt: 200},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: 100},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - p1 - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if _, err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 0 {
		t.Errorf("stale child priority must be skipped, got %d updates: %+v", len(c.updated), c.updated)
	}
}

func TestWriteSyncErrorsPreservesNotesPreview(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	dir := t.TempDir()

	ticket := &api.Ticket{
		Id:          "00000000-0000-0000-0000-0000eeeeeeee",
		Description: "sync error ticket",
		Notes:       "first line\nsecond line",
	}

	data, err := MarshalFileTicket(ticket, nil, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	yamlPath := TicketYAMLPath(dir)
	if writeErr := os.WriteFile(yamlPath, data, filePerm); writeErr != nil {
		t.Fatalf("writing yaml: %v", writeErr)
	}

	if writeErr := os.WriteFile(NotesPath(dir), []byte(ticket.GetNotes()), filePerm); writeErr != nil {
		t.Fatalf("writing notes: %v", writeErr)
	}

	writeSyncErrors(yamlPath, errBoom, loc)

	out, readErr := os.ReadFile(yamlPath) //nolint:gosec // path built from test temp dir
	if readErr != nil {
		t.Fatalf("reading yaml: %v", readErr)
	}

	if !strings.Contains(string(out), "- boom") {
		t.Errorf("expected sync error in output:\n%s", out)
	}

	want := "notes: ./notes.slowmo.md\n#   first line\n#   second line\n"
	if !strings.Contains(string(out), want) {
		t.Errorf("expected notes preview %q preserved in output:\n%s", want, out)
	}
}

func TestWriteSyncErrorsMissingNotesFileOmitsPreview(t *testing.T) {
	t.Parallel()

	loc := time.UTC
	dir := t.TempDir()

	ticket := &api.Ticket{
		Id:          "00000000-0000-0000-0000-0000ffffffff",
		Description: "sync error ticket",
		Notes:       "first line\nsecond line",
	}

	data, err := MarshalFileTicket(ticket, nil, nil, nil, loc, nil)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	yamlPath := TicketYAMLPath(dir)
	if writeErr := os.WriteFile(yamlPath, data, filePerm); writeErr != nil {
		t.Fatalf("writing yaml: %v", writeErr)
	}

	// No notes.slowmo.md is written: the preview must degrade to omitted.
	writeSyncErrors(yamlPath, errBoom, loc)

	out, readErr := os.ReadFile(yamlPath) //nolint:gosec // path built from test temp dir
	if readErr != nil {
		t.Fatalf("reading yaml: %v", readErr)
	}

	if !strings.Contains(string(out), "- boom") {
		t.Errorf("expected sync error in output:\n%s", out)
	}

	if strings.Contains(string(out), "#   ") {
		t.Errorf("expected no notes preview when notes file is missing:\n%s", out)
	}
}

func TestPushParentRefreshesChangedChildFile(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-0000000000d1"
	childID := "019632ab-0000-7000-8000-0000d1c14514"
	parentShort := ShortID(parentID) // "000000d1"
	childShort := ShortID(childID)   // "d1c14514"

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	if err := os.MkdirAll(childDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	childUpdatedAt := int64(100)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{
		Id: childID, Description: "open child", ParentId: &parentID,
		Order: &childOrder, UpdatedAt: childUpdatedAt,
	}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	// Parent file lists the child with a new priority (p2).
	parentYAML := "slowmo: true\ndescription: parent\nnotes: ./notes.slowmo.md\n" +
		"child_tickets:\n  - ./" + childShort + "/ticket.slowmo.yaml - p2 - open child\n"
	if err := os.WriteFile(TicketYAMLPath(parentDir), []byte(parentYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	// Child file currently has no priority.
	childYAML := "slowmo: true\ndescription: open child\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(childDir), []byte(childYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID, UpdatedAt: childUpdatedAt},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(parentDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, readErr := os.ReadFile(TicketYAMLPath(childDir))
	if readErr != nil {
		t.Fatal(readErr)
	}

	if !strings.Contains(string(got), "priority: 2") {
		t.Errorf("child file not refreshed with new priority:\n%s", got)
	}

	// Full regeneration must preserve the child's parent linkage.
	if !strings.Contains(string(got), "parent:") {
		t.Errorf("child file lost its parent line after refresh:\n%s", got)
	}
}

func TestPushParentSucceedsWhenChildRefreshFails(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-0000000000d2"
	childID := "019632ab-0000-7000-8000-0000d2c24514"
	parentShort := ShortID(parentID) // "000000d2"
	childShort := ShortID(childID)   // "d2c24514"

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	// A directory at the child's ticket.slowmo.yaml path makes the child file
	// write fail; refreshChildFile must swallow it.
	if err := os.MkdirAll(TicketYAMLPath(childDir), dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	childUpdatedAt := int64(100)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{
		Id: childID, Description: "open child", ParentId: &parentID,
		Order: &childOrder, UpdatedAt: childUpdatedAt,
	}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	parentYAML := "slowmo: true\ndescription: parent\nnotes: ./notes.slowmo.md\n" +
		"child_tickets:\n  - ./" + childShort + "/ticket.slowmo.yaml - p2 - open child\n"
	if err := os.WriteFile(TicketYAMLPath(parentDir), []byte(parentYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID, UpdatedAt: childUpdatedAt},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(parentDir), time.UTC, baseDir); err != nil {
		t.Fatalf("push must succeed even when a child file cannot be written: %v", err)
	}
}

// TestPushClearsNotesSidecarAndRecordsHash checks that a successful push after
// a notes conflict deletes notes.slowmo.server.md and records the pushed notes'
// hash, so the next pull treats the merged file as clean.
func TestPushClearsNotesSidecarAndRecordsHash(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	c := &mockPushClient{tickets: []*api.Ticket{notesTicket("v1\n", 1)}}

	if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
		t.Fatalf("Pull: %v", err)
	}

	ticketDir := TicketDir(baseDir, "aaaaaaaa")

	const merged = "v1\nmerged\n"
	if err := os.WriteFile(NotesPath(ticketDir), []byte(merged), filePerm); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(NotesServerPath(ticketDir), []byte("v2\n"), filePerm); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(ticketDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	if len(c.updated) != 1 || c.updated[0].GetNotes() != merged {
		t.Fatalf("expected one update with merged notes, got %+v", c.updated)
	}

	assertFileContent(t, NotesServerPath(ticketDir), nil)

	state, err := LoadState(baseDir)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := state.Tickets["aaaaaaaa"].NotesHash, hashNotes([]byte(merged)); got != want {
		t.Errorf("notes hash: got %s, want %s", got, want)
	}

	// A later pull with the merged notes on the server leaves everything clean.
	if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
		t.Fatalf("Pull after push: %v", err)
	}

	assertFileContent(t, NotesPath(ticketDir), new(merged))
	assertFileContent(t, NotesServerPath(ticketDir), nil)
}

// TestSetTicketPreservesNotesHash guards the parent/child refresh paths, which
// rewrite only ticket.slowmo.yaml and must not forget the notes hash.
func TestSetTicketPreservesNotesHash(t *testing.T) {
	t.Parallel()

	state := &State{Tickets: map[string]TicketState{}}
	state.SetTicketNotes("aaaaaaaa", fullIDA, 1, "h")
	state.SetTicket("aaaaaaaa", fullIDA, 2)

	if got := state.Tickets["aaaaaaaa"]; got.UpdatedAt != 2 || got.NotesHash != "h" {
		t.Errorf("got %+v, want updated_at 2 and notes hash preserved", got)
	}
}
