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
	parentID := int64(42)

	original := &api.Ticket{
		Id:          1,
		Description: "Test ticket",
		Priority:    3,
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

	if err := tickets.EditTicket(c, u, 1); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}
}

func TestEditTicketEmptyDescriptionRejected(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          1,
		Description: "Test ticket",
		Priority:    3,
		DaysInWeek:  5,
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: \"\"\npriority: 3\ndays_in_week: 5\nparent_id: null\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, 1); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketDaysInWeekOutOfRange(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          1,
		Description: "Test ticket",
		Priority:    3,
		DaysInWeek:  5,
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Test\npriority: 3\ndays_in_week: 10\nparent_id: null\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, 1); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketDueDateBeforeStartTime(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          1,
		Description: "Test ticket",
		Priority:    3,
		DaysInWeek:  5,
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()

	invalidYAML := []byte("description: Test\npriority: 3\ndays_in_week: 5\nparent_id: null\nstart_time: \"2026-04-15 09:00:00\"\ndue_date: \"2026-04-01 09:00:00\"\nclosed_at: \"\"\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, 1); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}

func TestEditTicketNotFound(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{},
	}
	u := testhelper.NewReturner()

	err := tickets.EditTicket(c, u, 999)
	if err == nil {
		t.Fatal("expected error for missing ticket")
	}
}

func buildExpectedYAML(t *testing.T, ticket *api.Ticket, loc *time.Location) []byte {
	t.Helper()

	type editableTicket struct {
		ParentID    *int64  `yaml:"parent_id"`
		Description string  `yaml:"description"`
		Notes       string  `yaml:"notes"`
		StartTime   string  `yaml:"start_time"`
		DueDate     string  `yaml:"due_date"`
		ClosedAt    string  `yaml:"closed_at"`
		Priority    int64   `yaml:"priority"`
		DaysInWeek  float32 `yaml:"days_in_week"`
	}

	et := editableTicket{
		Description: ticket.GetDescription(),
		Notes:       ticket.GetNotes(),
		Priority:    ticket.GetPriority(),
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
		Id:          1,
		Description: "Test ticket",
		Notes:       "old notes",
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()
	u.SetEdits([]byte("old notes"), []byte("new notes"))

	if err := tickets.EditNotes(c, u, 1); err != nil {
		t.Fatalf("EditNotes failed: %v", err)
	}
}

func TestEditNotesNoChange(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          1,
		Description: "Test ticket",
		Notes:       "same notes",
	}

	c := &TestTicketClient{
		Tickets: []*api.Ticket{original},
	}
	u := testhelper.NewReturner()
	u.SetEdits([]byte("same notes"), []byte("same notes"))

	if err := tickets.EditNotes(c, u, 1); err != nil {
		t.Fatalf("EditNotes failed: %v", err)
	}
}

func TestEditNotesTicketNotFound(t *testing.T) {
	t.Parallel()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{},
	}
	u := testhelper.NewReturner()

	err := tickets.EditNotes(c, u, 999)
	if err == nil {
		t.Fatal("expected error for missing ticket")
	}
}
