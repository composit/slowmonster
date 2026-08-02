package sync //nolint:testpackage // tests need access to package internals

import (
	"context"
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
)

// rootTicketYAML is a minimal on-disk ticket file for a root ticket named "root".
const rootTicketYAML = "slowmo: true\ndescription: root\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"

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

	parentID := "019632ab-0000-7000-8000-000000000001"
	closedID := "019632ab-0000-7000-8000-00005a232911" // short ID 5a232911
	openID := "019632ab-0000-7000-8000-000022316514"   // short ID 22316514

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

	if err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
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
