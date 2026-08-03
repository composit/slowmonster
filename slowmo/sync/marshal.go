package sync

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

const (
	// yamlIndent is the indentation width used when encoding FileTickets.
	yamlIndent = 2

	// notesPreviewMaxLines caps how many non-empty notes lines are echoed as
	// a comment preview under the notes: field.
	notesPreviewMaxLines = 4

	recurrenceDay   = "day"
	recurrenceWeek  = "week"
	recurrenceMonth = "month"
	recurrenceYear  = "year"
)

// Validation errors returned by ParseFileTicket / validateFileTicket.
var (
	ErrEmptyDescription      = errors.New("description must not be empty")
	ErrEmptyChildTicket      = errors.New("child ticket entries must not be empty")
	ErrRecurrencePairing     = errors.New("recurrence_count and recurrence_unit must be set together")
	ErrRecurrenceCountMin    = errors.New("recurrence_count must be at least 1")
	ErrRecurrenceUnitInvalid = errors.New("recurrence_unit must be one of: day, week, month, year")
	ErrRecurrenceNeedsAnchor = errors.New("a recurring ticket requires start_time")
)

// FileTicket is the YAML representation of a ticket stored on the filesystem.
//
// The field order below is deliberate: yaml.v3 emits keys in struct-declaration
// order, and this sequence is the on-disk layout users see and edit. Do not
// reorder these fields without intending to change the YAML output order.
type FileTicket struct { //nolint:govet // fieldalignment: declaration order is the on-disk YAML layout, not memory layout
	Slowmo          bool                     `yaml:"slowmo"`
	Description     string                   `yaml:"description"`
	CompletedAt     string                   `yaml:"completed_at"`
	ClosedAt        string                   `yaml:"closed_at"`
	Priority        *int64                   `yaml:"priority"`
	Notes           string                   `yaml:"notes"`
	LastSynced      string                   `yaml:"last_synced,omitempty"`
	Parent          string                   `yaml:"parent,omitempty"`
	ChildTickets    []string                 `yaml:"child_tickets"`
	RecurrenceCount *int64                   `yaml:"recurrence_count"`
	RecurrenceUnit  string                   `yaml:"recurrence_unit"`
	Times           []tickets.EditableTime   `yaml:"times"`
	Amounts         []tickets.EditableAmount `yaml:"amounts"`
	StartTime       string                   `yaml:"start_time"`
	SyncErrors      []string                 `yaml:"sync_errors,omitempty"`
}

// MarshalFileTicket converts an API ticket, its parent, children, times, and
// amounts into a FileTicket and marshals it to YAML bytes. parent is nil for
// root-level tickets, in which case no parent field is emitted.
func MarshalFileTicket(t *api.Ticket, children []*api.Ticket, times []*api.Time, amounts []*api.Amount, loc *time.Location, parent *api.Ticket) ([]byte, error) {
	ft := apiToFileTicket(t, loc)
	ft.Parent = formatParentPath(parent)
	ft.ChildTickets = formatChildPaths(children)

	sortTimesDesc(times)
	sortAmountsDesc(amounts)

	ft.Times = tickets.TimesToEditable(apiTimesToInternal(times), loc)
	ft.Amounts = tickets.AmountsToEditable(apiAmountsToInternal(amounts), loc)
	ft.LastSynced = time.Now().In(loc).Format(display.EditFormat)

	var buf bytes.Buffer

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(yamlIndent)

	if err := enc.Encode(ft); err != nil {
		return nil, fmt.Errorf("marshaling file ticket: %w", err)
	}

	return insertNotesPreview(buf.Bytes(), notesPreviewLines(t.GetNotes())), nil
}

// ParseFileTicket unmarshals YAML bytes into a FileTicket and validates it.
func ParseFileTicket(data []byte, loc *time.Location) (FileTicket, error) {
	cleaned := stripCommentLines(data)

	var ft FileTicket
	if err := yaml.Unmarshal(cleaned, &ft); err != nil {
		return FileTicket{}, fmt.Errorf("invalid YAML: %w", err)
	}

	resolveNowFields(&ft, loc)

	if err := validateFileTicket(&ft, loc); err != nil {
		return FileTicket{}, err
	}

	return ft, nil
}

// resolveNowFields replaces any "NOW" values in date fields with the
// current time formatted for editing.
func resolveNowFields(ft *FileTicket, loc *time.Location) {
	now := time.Now().In(loc).Format(display.EditFormat)

	resolve := func(s *string) {
		if strings.TrimSpace(strings.ToUpper(*s)) == "NOW" {
			*s = now
		}
	}

	resolve(&ft.StartTime)
	resolve(&ft.ClosedAt)
	resolve(&ft.CompletedAt)

	for i := range ft.Times {
		resolve(&ft.Times[i].StartedAt)
		resolve(&ft.Times[i].EndedAt)
	}

	for i := range ft.Amounts {
		resolve(&ft.Amounts[i].AmountedAt)
	}
}

// FileTicketToAPI builds an api.Ticket from a FileTicket and full UUID.
func FileTicketToAPI(ft *FileTicket, fullID string, parentFullID *string, loc *time.Location) *api.Ticket {
	t := &api.Ticket{
		Id:          fullID,
		Description: ft.Description,
		Priority:    ft.Priority,
		ParentId:    parentFullID,
	}

	setOptionalNanos := func(field string, target **int64) {
		if field == "" {
			return
		}

		parsed, err := time.ParseInLocation(display.EditFormat, field, loc)
		if err == nil {
			ns := parsed.UnixNano()
			*target = &ns
		}
	}

	setOptionalNanos(ft.StartTime, &t.StartTime)
	setOptionalNanos(ft.ClosedAt, &t.ClosedAt)
	setOptionalNanos(ft.CompletedAt, &t.CompletedAt)

	if ft.RecurrenceCount != nil {
		t.RecurrenceCount = ft.RecurrenceCount
	}

	if ft.RecurrenceUnit != "" {
		unit := ft.RecurrenceUnit
		t.RecurrenceUnit = &unit
	}

	return t
}

func apiToFileTicket(t *api.Ticket, loc *time.Location) FileTicket {
	internal := tickets.AToTicket(t)

	ft := FileTicket{
		Slowmo:          true,
		Description:     internal.Description,
		Notes:           "./notes.slowmo.md",
		Priority:        internal.Priority,
		StartTime:       tickets.OptionalTimeStr(internal.StartTime, loc),
		ClosedAt:        tickets.OptionalTimeStr(internal.ClosedAt, loc),
		CompletedAt:     tickets.OptionalTimeStr(internal.CompletedAt, loc),
		RecurrenceCount: internal.RecurrenceCount,
	}

	if internal.RecurrenceUnit != nil {
		ft.RecurrenceUnit = *internal.RecurrenceUnit
	}

	return ft
}

// notesPreviewLines returns up to notesPreviewMaxLines non-empty lines of
// notes, each formatted as a full-line YAML comment. Blank lines are skipped,
// not counted. Returns nil when notes have no content.
func notesPreviewLines(notes string) []string {
	var preview []string

	for line := range strings.SplitSeq(notes, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		preview = append(preview, "#   "+strings.TrimRight(line, "\r"))
		if len(preview) == notesPreviewMaxLines {
			break
		}
	}

	return preview
}

// insertNotesPreview splices preview comment lines into encoded YAML
// immediately after the top-level notes: line. Nested keys are indented, so
// matching the "notes:" prefix at column 0 is unambiguous. ParseFileTicket
// strips full-line comments, so the preview is invisible to parsing.
func insertNotesPreview(encoded []byte, preview []string) []byte {
	if len(preview) == 0 {
		return encoded
	}

	lines := strings.Split(string(encoded), "\n")
	out := make([]string, 0, len(lines)+len(preview))

	for _, line := range lines {
		out = append(out, line)

		if strings.HasPrefix(line, "notes:") {
			out = append(out, preview...)
		}
	}

	return []byte(strings.Join(out, "\n"))
}

// formatParentPath renders the parent reference stored on a child ticket: the
// relative path up to the parent's ticket.slowmo.yaml plus its description. It
// returns "" for root tickets (parent == nil) so the field is omitted.
func formatParentPath(parent *api.Ticket) string {
	if parent == nil {
		return ""
	}

	return fmt.Sprintf("%s - %s", ParentPath(), parent.GetDescription())
}

func formatChildPaths(children []*api.Ticket) []string {
	if len(children) == 0 {
		return nil
	}

	var paths []string

	for _, c := range children {
		if c.ClosedAt != nil {
			continue
		}

		path := ChildPath(ShortID(c.GetId()))

		if c.Priority != nil {
			paths = append(paths, fmt.Sprintf("%s - p%d - %s", path, c.GetPriority(), c.GetDescription()))
		} else {
			paths = append(paths, fmt.Sprintf("%s - %s", path, c.GetDescription()))
		}
	}

	if len(paths) == 0 {
		return nil
	}

	return paths
}

// sortTimesDesc orders times so the most recent entry (by StartedAt) is first.
func sortTimesDesc(times []*api.Time) {
	sort.SliceStable(times, func(i, j int) bool {
		return times[i].GetStartedAt() > times[j].GetStartedAt()
	})
}

// sortAmountsDesc orders amounts so the most recent entry (by AmountedAt) is first.
func sortAmountsDesc(amounts []*api.Amount) {
	sort.SliceStable(amounts, func(i, j int) bool {
		return amounts[i].GetAmountedAt() > amounts[j].GetAmountedAt()
	})
}

func apiTimesToInternal(apiTimes []*api.Time) []tickets.Time {
	times := make([]tickets.Time, 0, len(apiTimes))
	for _, t := range apiTimes {
		times = append(times, tickets.AToTime(t))
	}

	return times
}

func apiAmountsToInternal(apiAmounts []*api.Amount) []tickets.Amount {
	amounts := make([]tickets.Amount, 0, len(apiAmounts))
	for _, a := range apiAmounts {
		amounts = append(amounts, tickets.AToAmount(a))
	}

	return amounts
}

func validateFileTicket(ft *FileTicket, loc *time.Location) error {
	if strings.TrimSpace(ft.Description) == "" {
		return ErrEmptyDescription
	}

	if err := validateFileTicketTimes(ft, loc); err != nil {
		return err
	}

	if err := validateFileRecurrence(ft); err != nil {
		return err
	}

	return validateChildEntries(ft)
}

func validateFileTicketTimes(ft *FileTicket, loc *time.Location) error {
	timeFields := []struct {
		value string
		name  string
	}{
		{ft.StartTime, "start_time"},
		{ft.ClosedAt, "closed_at"},
		{ft.CompletedAt, "completed_at"},
	}

	for _, f := range timeFields {
		if f.value == "" {
			continue
		}

		if _, err := time.ParseInLocation(display.EditFormat, f.value, loc); err != nil {
			return fmt.Errorf("invalid %s %q: %w", f.name, f.value, err)
		}
	}

	return nil
}

func validateChildEntries(ft *FileTicket) error {
	for _, entry := range ft.ChildTickets {
		if !IsChildPath(ChildPathFromEntry(entry)) && strings.TrimSpace(entry) == "" {
			return ErrEmptyChildTicket
		}
	}

	return nil
}

func validateFileRecurrence(ft *FileTicket) error {
	hasCount := ft.RecurrenceCount != nil
	hasUnit := ft.RecurrenceUnit != ""

	if hasCount != hasUnit {
		return ErrRecurrencePairing
	}

	if !hasCount {
		return nil
	}

	if *ft.RecurrenceCount < 1 {
		return ErrRecurrenceCountMin
	}

	switch ft.RecurrenceUnit {
	case recurrenceDay, recurrenceWeek, recurrenceMonth, recurrenceYear:
	default:
		return ErrRecurrenceUnitInvalid
	}

	if ft.StartTime == "" {
		return ErrRecurrenceNeedsAnchor
	}

	return nil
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
