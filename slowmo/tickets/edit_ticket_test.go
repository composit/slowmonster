package tickets_test

import (
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// testEditClient implements tickets.EditClient for testing.
type testEditClient struct {
	*TestTicketClient
	Times         []*api.Time
	Amounts       []*api.Amount
	timeCreates   int
	timeUpdates   int
	timeDeletes   int
	amountCreates int
	amountUpdates int
	amountDeletes int
}

func (c *testEditClient) GetTimes(_ *api.TimeQuery) ([]*api.Time, error) {
	return c.Times, nil
}

func (c *testEditClient) CreateTime(_ *api.Time) error {
	c.timeCreates++
	return nil
}

func (c *testEditClient) UpdateTime(_ *api.Time) error {
	c.timeUpdates++
	return nil
}

func (c *testEditClient) DeleteTime(_ *api.Time) error {
	c.timeDeletes++
	return nil
}

func (c *testEditClient) GetAmounts(_ *api.AmountQuery) ([]*api.Amount, error) {
	return c.Amounts, nil
}

func (c *testEditClient) CreateAmount(_ *api.Amount) error {
	c.amountCreates++
	return nil
}

func (c *testEditClient) UpdateAmount(_ *api.Amount) error {
	c.amountUpdates++
	return nil
}

func (c *testEditClient) DeleteAmount(_ *api.Amount) error {
	c.amountDeletes++
	return nil
}

func newTestEditClient(tickets ...*api.Ticket) *testEditClient {
	return &testEditClient{
		TestTicketClient: &TestTicketClient{Tickets: tickets},
	}
}

func TestEditTicketRoundTrip(t *testing.T) {
	t.Parallel()

	st := int64(1743400000000000000)
	dd := int64(1744000000000000000)
	parentID := "42"

	p := int64(3)
	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
		Priority:    &p,
		DaysInWeek:  5,
		ParentId:    &parentID,
		StartTime:   &st,
		DueDate:     &dd,
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	yamlContent := buildExpectedYAML(t, original, u.Location())
	u.SetEditQueue(yamlContent)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}
}

func TestEditTicketEmptyDescriptionRejected(t *testing.T) {
	t.Parallel()

	p := int64(3)
	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
		Priority:    &p,
		DaysInWeek:  5,
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: \"\"\npriority: 3\ndays_in_week: 5\nparent_id: null\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketDaysInWeekOutOfRange(t *testing.T) {
	t.Parallel()

	p := int64(3)
	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
		Priority:    &p,
		DaysInWeek:  5,
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Test\npriority: 3\ndays_in_week: 10\nparent_id: null\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketDueDateBeforeStartTime(t *testing.T) {
	t.Parallel()

	p := int64(3)
	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
		Priority:    &p,
		DaysInWeek:  5,
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Test\npriority: 3\ndays_in_week: 5\nparent_id: null\nstart_time: \"2026-04-15 09:00:00\"\ndue_date: \"2026-04-01 09:00:00\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketNotFound(t *testing.T) {
	t.Parallel()

	c := newTestEditClient()
	u := testhelper.NewReturner()

	err := tickets.EditTicket(c, u, "999")
	if err == nil {
		t.Fatal("expected error for missing ticket")
	}
}

func buildExpectedYAML(t *testing.T, ticket *api.Ticket, loc *time.Location) []byte {
	t.Helper()

	type editableTicket struct {
		ParentID     *string  `yaml:"parent_id"`
		Description  string   `yaml:"description"`
		Notes        string   `yaml:"notes"`
		StartTime    string   `yaml:"start_time"`
		DueDate      string   `yaml:"due_date"`
		ClosedAt     string   `yaml:"closed_at"`
		Priority     *int64   `yaml:"priority"`
		DaysInWeek   float32  `yaml:"days_in_week"`
		ChildTickets []string `yaml:"child_tickets"`
	}

	et := editableTicket{
		Description: ticket.GetDescription(),
		Notes:       ticket.GetNotes(),
		Priority:    ticket.Priority,
		DaysInWeek:  float32(ticket.GetDaysInWeek()),
		ParentID:    ticket.ParentId,
	}

	if ticket.StartTime != nil {
		st := time.Unix(0, ticket.GetStartTime()).In(loc)
		et.StartTime = st.Format("2006-01-02 15:04:05")
	}

	if ticket.DueDate != nil {
		dd := time.Unix(0, ticket.GetDueDate()).In(loc)
		et.DueDate = dd.Format("2006-01-02 15:04:05")
	}

	b, err := yaml.Marshal(et)
	if err != nil {
		t.Fatalf("failed to build expected YAML: %v", err)
	}

	return b
}

func TestEditNotesUpdates(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
		Notes:       "old notes",
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()
	u.SetEdits([]byte("old notes"), []byte("new notes"))

	if err := tickets.EditNotes(c, u, "1"); err != nil {
		t.Fatalf("EditNotes failed: %v", err)
	}
}

func TestEditNotesNoChange(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
		Notes:       "same notes",
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()
	u.SetEdits([]byte("same notes"), []byte("same notes"))

	if err := tickets.EditNotes(c, u, "1"); err != nil {
		t.Fatalf("EditNotes failed: %v", err)
	}
}

func TestEditNotesTicketNotFound(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{},
	}
	u := testhelper.NewReturner()

	err := tickets.EditNotes(c, u, "999")
	if err == nil {
		t.Fatal("expected error for missing ticket")
	}
}

func TestEditTicketCreatesChildTickets(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"Task A\"\n- \"Task B\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if len(c.CreatedTickets) != 2 {
		t.Fatalf("expected 2 created tickets, got %d", len(c.CreatedTickets))
	}

	if c.CreatedTickets[0].GetDescription() != "Task A" {
		t.Errorf("expected first child description 'Task A', got %q", c.CreatedTickets[0].GetDescription())
	}

	if c.CreatedTickets[1].GetDescription() != "Task B" {
		t.Errorf("expected second child description 'Task B', got %q", c.CreatedTickets[1].GetDescription())
	}

	parentID := "1"
	if c.CreatedTickets[0].ParentId == nil || *c.CreatedTickets[0].ParentId != parentID {
		t.Errorf("expected first child parent_id %s, got %v", parentID, c.CreatedTickets[0].ParentId)
	}

	// New children should have order values
	if c.CreatedTickets[0].Order == nil {
		t.Error("expected first child to have order value")
	}

	if c.CreatedTickets[1].Order == nil {
		t.Error("expected second child to have order value")
	}

	if c.CreatedTickets[0].Order != nil && c.CreatedTickets[1].Order != nil {
		if *c.CreatedTickets[0].Order >= *c.CreatedTickets[1].Order {
			t.Errorf("expected first child order < second, got %f >= %f",
				*c.CreatedTickets[0].Order, *c.CreatedTickets[1].Order)
		}
	}
}

func TestEditTicketEmptyChildTicketsList(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if len(c.CreatedTickets) != 0 {
		t.Fatalf("expected 0 created tickets, got %d", len(c.CreatedTickets))
	}
}

func TestEditTicketEmptyChildDescriptionRejected(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n  - \"\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}

	if len(c.CreatedTickets) != 0 {
		t.Fatalf("expected 0 created tickets after validation failure, got %d", len(c.CreatedTickets))
	}
}

func TestEditTicketShowsExistingChildren(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	parentID := "1"

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "Open child",
		ParentId:    &parentID,
	}
	child2 := &api.Ticket{
		Id:          "019632ab-5678-7000-8000-000000000002",
		Description: "Closed child",
		ParentId:    &parentID,
		ClosedAt:    &closedAt,
	}

	c := newTestEditClient(parent, child1, child2)
	u := testhelper.NewReturner()

	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"019632ab: Open child\"\n- \"019632ab: Closed child\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}
}

func TestEditTicketWithTimesUpdate(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
	}

	c := newTestEditClient(original)
	c.Times = []*api.Time{{
		Id:          "t1",
		TicketId:    "1",
		Description: "Test ticket",
		StartedAt:   1483228861000000000, // 2017-01-01 00:01:01 UTC
		EndedAt:     1483228863000000000, // 2017-01-01 00:01:03 UTC
	}}

	u := testhelper.NewReturner()

	edited := []byte("description: Test ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes:\n- id: t1\n  started_at: \"2017-01-02 00:01:01\"\n  ended_at: \"2017-01-02 00:01:03\"\namounts: []\n")
	u.SetEditQueue(edited)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if c.timeUpdates != 1 {
		t.Errorf("expected 1 time update, got %d", c.timeUpdates)
	}
}

func TestEditTicketTimesCreate(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	edited := []byte("description: Test ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes:\n- started_at: \"2017-01-01 00:01:01\"\n  ended_at: \"2017-01-01 00:01:03\"\namounts: []\n")
	u.SetEditQueue(edited)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if c.timeCreates != 1 {
		t.Errorf("expected 1 time create, got %d", c.timeCreates)
	}
}

func TestEditTicketTimesDelete(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
	}

	c := newTestEditClient(original)
	c.Times = []*api.Time{{
		Id:          "t1",
		TicketId:    "1",
		Description: "Test ticket",
		StartedAt:   1483228861000000000,
		EndedAt:     1483228863000000000,
	}}

	u := testhelper.NewReturner()

	edited := []byte("description: Test ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes: []\namounts: []\n")
	u.SetEditQueue(edited)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if c.timeDeletes != 1 {
		t.Errorf("expected 1 time delete, got %d", c.timeDeletes)
	}
}

func TestEditTicketNoTimesOrAmounts(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Test ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	edited := []byte("description: Test ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes: []\namounts: []\n")
	u.SetEditQueue(edited)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if c.timeCreates+c.timeUpdates+c.timeDeletes != 0 {
		t.Error("expected no time operations")
	}

	if c.amountCreates+c.amountUpdates+c.amountDeletes != 0 {
		t.Error("expected no amount operations")
	}
}

func TestEditTicketReordersExistingChildren(t *testing.T) {
	t.Parallel()

	parentID := "1"
	order1 := float64(1.0)
	order2 := float64(2.0)

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "First child",
		ParentId:    &parentID,
		Order:       &order1,
	}
	child2 := &api.Ticket{
		Id:          "019632ab-5678-7000-8000-000000000002",
		Description: "Second child",
		ParentId:    &parentID,
		Order:       &order2,
	}

	c := newTestEditClient(parent, child1, child2)
	u := testhelper.NewReturner()

	// Reverse the order of children
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"019632ab: Second child\"\n- \"019632ab: First child\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	// The parent ticket update plus order updates for moved children
	if len(c.UpdatedTickets) < 2 {
		t.Fatalf("expected at least 2 updates (parent + order changes), got %d", len(c.UpdatedTickets))
	}

	// Order updates must preserve child ticket data (description, parent_id).
	for _, u := range c.UpdatedTickets[1:] {
		if u.GetDescription() == "" {
			t.Errorf("order update for %s has empty description", u.GetId())
		}

		if u.ParentId == nil {
			t.Errorf("order update for %s lost parent_id", u.GetId())
		}
	}
}

func TestEditTicketNewChildBetweenExisting(t *testing.T) {
	t.Parallel()

	parentID := "1"
	order1 := float64(1.0)
	order2 := float64(2.0)

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "First child",
		ParentId:    &parentID,
		Order:       &order1,
	}
	child2 := &api.Ticket{
		Id:          "019632ab-5678-7000-8000-000000000002",
		Description: "Second child",
		ParentId:    &parentID,
		Order:       &order2,
	}

	c := newTestEditClient(parent, child1, child2)
	u := testhelper.NewReturner()

	// Insert new child between existing ones
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"019632ab: First child\"\n- \"New middle child\"\n- \"019632ab: Second child\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if len(c.CreatedTickets) != 1 {
		t.Fatalf("expected 1 created ticket, got %d", len(c.CreatedTickets))
	}

	if c.CreatedTickets[0].GetDescription() != "New middle child" {
		t.Errorf("expected 'New middle child', got %q", c.CreatedTickets[0].GetDescription())
	}

	if c.CreatedTickets[0].Order == nil {
		t.Fatal("expected new child to have order value")
	}

	if *c.CreatedTickets[0].Order != 1.5 {
		t.Errorf("expected order 1.5 (between 1.0 and 2.0), got %f", *c.CreatedTickets[0].Order)
	}
}

func TestEditTicketMissingExistingChildRejected(t *testing.T) {
	t.Parallel()

	parentID := "1"

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "First child",
		ParentId:    &parentID,
	}

	c := newTestEditClient(parent, child1)
	u := testhelper.NewReturner()

	// Missing child1 from the list — should re-prompt, then empty file aborts
	invalidYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes: []\namounts: []\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}
