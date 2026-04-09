package tickets

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// editableTime is the YAML representation of a time entry for the combined edit.
type editableTime struct {
	ID        string `yaml:"id,omitempty"`
	StartedAt string `yaml:"started_at"`
	EndedAt   string `yaml:"ended_at"`
}

// editableAmount is the YAML representation of an amount entry for the combined edit.
type editableAmount struct {
	ID         string  `yaml:"id,omitempty"`
	Amount     float64 `yaml:"amount"`
	AmountedAt string  `yaml:"amounted_at"`
}

// EditClient combines the client interfaces needed for the combined ticket edit.
type EditClient interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
}

// editableTicket is the YAML-friendly representation of a ticket for editing.
type editableTicket struct {
	ParentID     *string          `yaml:"parent_id"`
	Description  string           `yaml:"description"`
	Notes        string           `yaml:"notes"`
	StartTime    string           `yaml:"start_time"`
	DueDate      string           `yaml:"due_date"`
	ClosedAt     string           `yaml:"closed_at"`
	Priority     *int64           `yaml:"priority"`
	DaysInWeek   float32          `yaml:"days_in_week"`
	ChildTickets []string         `yaml:"child_tickets"`
	Times        []editableTime   `yaml:"times"`
	Amounts      []editableAmount `yaml:"amounts"`
}

var (
	// ErrTicketNotFound is returned when a ticket ID does not match any ticket.
	ErrTicketNotFound        = errors.New("ticket not found")
	errEmptyDescription      = errors.New("description must not be empty")
	errDaysInWeekRange       = errors.New("days_in_week must be between 0 and 7")
	errDueDateBeforeStart    = errors.New("due_date must be after start_time")
	errEmptyChildDescription = errors.New("child ticket descriptions must not be empty")
)

// EditTicket opens a ticket in the user's editor for YAML-based editing,
// including the ticket's times and amounts.
func EditTicket(c EditClient, u ui.Interactor, ticketID string) error {
	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	ticket, err := findTicketInList(allTickets, ticketID)
	if err != nil {
		return err
	}

	apiChildren := findChildren(allTickets, ticketID)
	children := apiChildrenToInfo(apiChildren)

	internal := aToTicket(ticket)
	et := ticketToEditable(&internal, u.Location())

	apiTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching times: %w", err)
	}

	times := make([]Time, 0, len(apiTimes))
	for _, t := range apiTimes {
		times = append(times, aToTime(t))
	}

	apiAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching amounts: %w", err)
	}

	amounts := make([]Amount, 0, len(apiAmounts))
	for _, a := range apiAmounts {
		amounts = append(amounts, aToAmount(a))
	}

	et.Times = timesToEditable(times, u.Location())
	et.Amounts = amountsToEditable(amounts, u.Location())

	content, err := marshalWithChildren(et, children)
	if err != nil {
		return fmt.Errorf("marshaling ticket to YAML: %w", err)
	}

	return editLoop(c, u, content, ticket.GetId(), children, apiChildren, times, amounts)
}

func findTicket(c client.TicketClient, ticketID string) (*api.Ticket, error) {
	allTickets, err := c.GetTickets()
	if err != nil {
		return nil, fmt.Errorf("fetching tickets: %w", err)
	}

	return findTicketInList(allTickets, ticketID)
}

func findTicketInList(tickets []*api.Ticket, ticketID string) (*api.Ticket, error) {
	for _, t := range tickets {
		if t.GetId() == ticketID {
			return t, nil
		}
	}

	return nil, fmt.Errorf("%w: %s", ErrTicketNotFound, ticketID)
}

func findChildren(tickets []*api.Ticket, parentID string) []*api.Ticket {
	var children []*api.Ticket

	for _, t := range tickets {
		if t.ParentId != nil && *t.ParentId == parentID {
			children = append(children, t)
		}
	}

	return children
}

func editLoop(c EditClient, u ui.Interactor, content []byte, ticketID string, children []childInfo, apiChildren []*api.Ticket, origTimes []Time, origAmounts []Amount) error {
	for {
		edited, editErr := u.Edit(content, ".yaml")
		if editErr != nil {
			return fmt.Errorf("editing ticket: %w", editErr)
		}

		if strings.TrimSpace(string(edited)) == "" {
			u.Displayln("Empty file, aborting edit.")

			return nil
		}

		parsed, parseErr := parseEditableTicket(edited, u.Location())
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)

			continue
		}

		// Validate all existing children are still present.
		_, _, parseErr = parseChildEntries(parsed.ChildTickets, children)
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)

			continue
		}

		newTimes, parseErr := convertEditableTimes(parsed.Times, ticketID, u.Location())
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)

			continue
		}

		newAmounts, parseErr := convertEditableAmounts(parsed.Amounts, ticketID, u.Location())
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)

			continue
		}

		// Build unified order list and compute minimal order changes.
		allItems, newDescs := buildOrderedItems(parsed.ChildTickets, children)
		results := calculateOrderValues(allItems)

		updated := editableToAPI(&parsed, ticketID)

		if err := c.UpdateTicket(updated); err != nil {
			return fmt.Errorf("updating ticket: %w", err)
		}

		childByID := make(map[string]*api.Ticket, len(apiChildren))
		for _, ch := range apiChildren {
			childByID[ch.GetId()] = ch
		}

		if err := applyOrderUpdates(c, results, childByID); err != nil {
			return fmt.Errorf("updating child order: %w", err)
		}

		if err := createOrderedChildTickets(c, u, ticketID, results, newDescs); err != nil {
			return err
		}

		td := diffTimes(origTimes, newTimes)
		ad := diffAmounts(origAmounts, newAmounts)

		hasOrderChanges := hasOrderUpdates(results) || len(newDescs) > 0
		hasTimeChanges := len(td.Creates)+len(td.Updates)+len(td.Deletes) > 0
		hasAmountChanges := len(ad.Creates)+len(ad.Updates)+len(ad.Deletes) > 0
		hasTicketChanges := string(edited) != string(content)

		if !hasTicketChanges && !hasOrderChanges && !hasTimeChanges && !hasAmountChanges {
			u.Displayln("No changes made.")

			return nil
		}

		u.Displayf("Ticket %s updated.\n", ticketID)

		displayTimeDiff(u, td)
		displayAmountDiff(u, ad)

		if hasTimeChanges || hasAmountChanges {
			if waitErr := u.Wait(); waitErr != nil {
				return fmt.Errorf("error getting user input on diff: %w", waitErr)
			}
		}

		if hasTimeChanges {
			if err := submitTimeUpdates(c, td); err != nil {
				return fmt.Errorf("submitting time updates: %w", err)
			}
		}

		if hasAmountChanges {
			if err := submitAmountUpdates(c, ad); err != nil {
				return fmt.Errorf("submitting amount updates: %w", err)
			}
		}

		return nil
	}
}

func marshalWithChildren(et editableTicket, children []childInfo) ([]byte, error) {
	et.ChildTickets = formatChildEntries(children)

	return yaml.Marshal(et)
}

func ticketToEditable(t *Ticket, loc *time.Location) editableTicket {
	return editableTicket{
		Description: t.Description,
		Notes:       t.Notes,
		Priority:    t.Priority,
		DaysInWeek:  t.DaysInWeek,
		ParentID:    t.ParentID,
		StartTime:   optionalTimeStr(t.StartTime, loc),
		DueDate:     optionalTimeStr(t.DueDate, loc),
		ClosedAt:    optionalTimeStr(t.ClosedAt, loc),
	}
}

func optionalTimeStr(t *time.Time, loc *time.Location) string {
	if t == nil || t.IsZero() {
		return ""
	}

	return t.In(loc).Format(display.EditFormat)
}

func parseEditableTicket(data []byte, loc *time.Location) (editableTicket, error) {
	cleaned := stripCommentLines(data)

	var et editableTicket
	if err := yaml.Unmarshal(cleaned, &et); err != nil {
		return editableTicket{}, fmt.Errorf("invalid YAML: %w", err)
	}

	if err := validateEditable(&et, loc); err != nil {
		return editableTicket{}, err
	}

	return et, nil
}

func stripCommentLines(data []byte) []byte {
	lines := strings.Split(string(data), "\n")
	filtered := make([]string, 0, len(lines))

	for _, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			filtered = append(filtered, line)
		}
	}

	return []byte(strings.Join(filtered, "\n"))
}

func validateEditable(et *editableTicket, loc *time.Location) error {
	if strings.TrimSpace(et.Description) == "" {
		return errEmptyDescription
	}

	if et.DaysInWeek < 0 || et.DaysInWeek > 7 {
		return errDaysInWeekRange
	}

	if err := validateTimeField(et.StartTime, "start_time", loc); err != nil {
		return err
	}

	if err := validateTimeField(et.DueDate, "due_date", loc); err != nil {
		return err
	}

	if err := validateTimeField(et.ClosedAt, "closed_at", loc); err != nil {
		return err
	}

	if err := validateDateOrder(et.StartTime, et.DueDate, loc); err != nil {
		return err
	}

	for _, desc := range et.ChildTickets {
		if strings.TrimSpace(desc) == "" {
			return errEmptyChildDescription
		}
	}

	return nil
}

func validateTimeField(value, name string, loc *time.Location) error {
	if value == "" {
		return nil
	}

	if _, err := time.ParseInLocation(display.EditFormat, value, loc); err != nil {
		return fmt.Errorf("invalid %s %q: %w", name, value, err)
	}

	return nil
}

func validateDateOrder(startTime, dueDate string, loc *time.Location) error {
	if startTime == "" || dueDate == "" {
		return nil
	}

	st, err := time.ParseInLocation(display.EditFormat, startTime, loc)
	if err != nil {
		return fmt.Errorf("invalid start_time %q: %w", startTime, err)
	}

	dd, err := time.ParseInLocation(display.EditFormat, dueDate, loc)
	if err != nil {
		return fmt.Errorf("invalid due_date %q: %w", dueDate, err)
	}

	if !dd.After(st) {
		return errDueDateBeforeStart
	}

	return nil
}

func editableToAPI(et *editableTicket, id string) *api.Ticket {
	t := &api.Ticket{
		Id:          id,
		Description: et.Description,
		Notes:       et.Notes,
		Priority:    et.Priority,
		DaysInWeek:  float64(et.DaysInWeek),
		ParentId:    et.ParentID,
	}

	if et.StartTime != "" {
		st, err := time.Parse(display.EditFormat, et.StartTime)
		if err == nil {
			ns := st.UnixNano()
			t.StartTime = &ns
		}
	}

	if et.DueDate != "" {
		dd, err := time.Parse(display.EditFormat, et.DueDate)
		if err == nil {
			ns := dd.UnixNano()
			t.DueDate = &ns
		}
	}

	if et.ClosedAt != "" {
		ca, err := time.Parse(display.EditFormat, et.ClosedAt)
		if err == nil {
			ns := ca.UnixNano()
			t.ClosedAt = &ns
		}
	}

	return t
}

func prependError(content []byte, err error) []byte {
	lines := strings.Split(err.Error(), "\n")
	var b strings.Builder

	for _, line := range lines {
		fmt.Fprintf(&b, "# Error: %s\n", line)
	}

	b.WriteString("# Fix the issue below and save, or empty the file to abort.\n")

	return []byte(b.String() + string(content))
}

func convertEditableTimes(ets []editableTime, ticketID string, loc *time.Location) ([]Time, error) {
	times := make([]Time, 0, len(ets))

	for _, et := range ets {
		t := Time{
			ID:       et.ID,
			TicketID: ticketID,
		}

		var err error

		t.StartedAt, err = parseOptionalTime(strings.TrimSpace(et.StartedAt), loc)
		if err != nil {
			return nil, fmt.Errorf("invalid started_at %q: %w", et.StartedAt, err)
		}

		t.EndedAt, err = parseOptionalTime(strings.TrimSpace(et.EndedAt), loc)
		if err != nil {
			return nil, fmt.Errorf("invalid ended_at %q: %w", et.EndedAt, err)
		}

		times = append(times, t)
	}

	return times, nil
}

func convertEditableAmounts(eas []editableAmount, ticketID string, loc *time.Location) ([]Amount, error) {
	amounts := make([]Amount, 0, len(eas))

	for _, ea := range eas {
		a := Amount{
			ID:       ea.ID,
			TicketID: ticketID,
			Amount:   ea.Amount,
		}

		t, err := parseOptionalTime(strings.TrimSpace(ea.AmountedAt), loc)
		if err != nil {
			return nil, fmt.Errorf("invalid amounted_at %q: %w", ea.AmountedAt, err)
		}

		if t != nil {
			a.AmountedAt = *t
		}

		amounts = append(amounts, a)
	}

	return amounts, nil
}

func timesToEditable(times []Time, loc *time.Location) []editableTime {
	et := make([]editableTime, 0, len(times))

	for _, t := range times {
		et = append(et, editableTime{
			ID:        t.ID,
			StartedAt: display.EditTimeStr(t.StartedAt, loc),
			EndedAt:   display.EditTimeStr(t.EndedAt, loc),
		})
	}

	return et
}

func amountsToEditable(amounts []Amount, loc *time.Location) []editableAmount {
	ea := make([]editableAmount, 0, len(amounts))

	for _, a := range amounts {
		ea = append(ea, editableAmount{
			ID:         a.ID,
			Amount:     a.Amount,
			AmountedAt: display.EditTimeStr(&a.AmountedAt, loc),
		})
	}

	return ea
}

func parseOptionalTime(s string, loc *time.Location) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}

	t, err := time.ParseInLocation(display.EditFormat, s, loc)
	if err != nil {
		return nil, err
	}

	t = t.UTC()

	return &t, nil
}
