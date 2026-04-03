package tickets_test

import (
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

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

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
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

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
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

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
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

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Test\npriority: 3\ndays_in_week: 5\nparent_id: null\nstart_time: \"2026-04-15 09:00:00\"\ndue_date: \"2026-04-01 09:00:00\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketNotFound(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{},
	}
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

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: 0\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n  - \"Task A\"\n  - \"Task B\"\n")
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
}

func TestEditTicketEmptyChildTicketsList(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: 0\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\n")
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

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: 0\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n  - \"\"\n")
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
		Id:          "10",
		Description: "Open child",
		ParentId:    &parentID,
	}
	child2 := &api.Ticket{
		Id:          "12",
		Description: "Closed child",
		ParentId:    &parentID,
		ClosedAt:    &closedAt,
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{parent, child1, child2},
	}
	u := testhelper.NewReturner()

	// The edit queue: first return unchanged YAML to check what was presented,
	// but since we can't inspect the input with SetEditQueue, we just verify
	// the round-trip works with children present.
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: 0\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}
}
