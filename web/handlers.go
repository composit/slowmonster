package web

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/credentials"
	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

type handlers struct {
	tmpl                *template.Template
	publicKey           *ecdsa.PublicKey
	wa                  *webauthn.WebAuthn
	sessions            *internalwa.Sessions
	recoveryLimiter     *recovery.Limiter
	pollGuard           *devicecodes.PollGuard
	userCodeLockout     *devicecodes.UserCodeLockout
	privateKeyFile      string
	publicHTTPBaseURL   string
	issuer              oauth.Issuer
	pollIntervalSeconds int
	cookiesSecure       bool
}

type pageData struct {
	ChildCounts        map[uuid.UUID]int
	Ticket             *tickets.Ticket
	Executed           *reports.Executed
	Report             *reports.Report
	RunningTime        *tickets.Time
	Amount             *tickets.Amount
	Time               *tickets.Time
	Next               string
	CSRFToken          string
	TokenName          string
	ClientName         string
	ParentID           string
	UserCode           string
	TimezoneName       string
	Title              string
	ActiveNav          string // "tickets" | "reports" | "priorities" | "search"; empty = no tab highlighted
	Banner             string
	Error              string
	Query              string
	Amounts            []tickets.Amount
	RecoveryCodes      []string
	IANAZones          []string
	Reports            []reports.Report
	Times              []tickets.Time
	Tickets            []tickets.Ticket
	RunningTimers      []tickets.Time
	Credentials        []credentials.Credential
	PriorityRows       []priorityRow
	Breadcrumbs        []tickets.Ticket
	PriorityLevels     []priorityCount
	SearchResults      []searchResultView
	ChildCount         int
	UnprioritizedCount int
	RecoveryCodeCount  int
	PriorityLevel      int64
	TimezoneIsSet      bool
	Saved              bool
}

// searchResultView is a search hit prepared for rendering: the ticket plus
// snippet HTML with matched terms wrapped in <mark>.
type searchResultView struct {
	DescSnippet  template.HTML
	NotesSnippet template.HTML
	Ticket       tickets.Ticket
}

// highlightSnippet converts a ts_headline snippet (raw source text with
// tickets.HighlightStart/HighlightEnd sentinels around matches) into safe HTML.
//
// XSS safety comes entirely from the first HTMLEscapeString call, which
// neutralizes any HTML-special characters in the source text (e.g. "<script>"
// becomes "&lt;script&gt;"). The sentinels are Unicode private-use code points
// (U+E000 / U+E001) and are not HTML-special, so they pass through that
// escaping unchanged. They are then swapped for the only intentional markup,
// <mark>/</mark>.
//
// The inner HTMLEscapeString calls on the sentinel constants are a no-op today
// (private-use code points have no HTML representation) but are kept
// defensively in case the constants ever change.
func highlightSnippet(s string) template.HTML {
	escaped := template.HTMLEscapeString(s)
	escaped = strings.ReplaceAll(escaped, template.HTMLEscapeString(tickets.HighlightStart), "<mark>")
	escaped = strings.ReplaceAll(escaped, template.HTMLEscapeString(tickets.HighlightEnd), "</mark>")

	return template.HTML(escaped) //nolint:gosec // sentinels are the only markup; all source text is escaped above
}

func userIDFromRequest(r *http.Request) uuid.UUID {
	return r.Context().Value(keys.UserID{}).(uuid.UUID) //nolint:forcetypeassert,errcheck // guaranteed by auth middleware
}

// safeNext returns a path-only redirect target if it is a same-origin
// relative path (starts with "/", does not start with "//"). Anything
// else collapses to the default ("/").
func safeNext(next string) string {
	if next == "" {
		return "/"
	}

	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}

	return next
}

// locFromRequest returns the *time.Location stored on the request context by
// the auth middleware. Callers in protected routes can rely on it being
// non-nil; callers in unauthenticated routes (login) must not call this.
func locFromRequest(r *http.Request) *time.Location {
	return r.Context().Value(keys.Timezone{}).(*time.Location) //nolint:forcetypeassert,errcheck // guaranteed by auth middleware
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("Hx-Request") == "true"
}

// completedControlRequest reports whether a /tickets/{id}/complete toggle was
// triggered by the detail-page "Completed" control (which targets
// #ticket-completed-<id>) rather than the list-page checkbox (which targets
// #ticket-<id>). It lets toggleComplete render the right fragment back.
func completedControlRequest(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Hx-Target"), "ticket-completed-")
}

// loginPage renders the login form.
func (h *handlers) loginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "login.html", pageData{
		Title: "Login",
		Next:  r.URL.Query().Get("next"),
	})
}

// loginSubmit processes the login form.
func (h *handlers) loginSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	username := r.FormValue("username")
	password := r.FormValue("password")
	next := r.FormValue("next")

	session, err := auth.Login(r.Context(), username, password, h.privateKeyFile)
	if err != nil {
		slog.WarnContext(r.Context(), "login failed", "username", username, "error", err)
		h.render(w, r, "login.html", pageData{Title: "Login", Error: "Invalid username or password", Next: next})

		return
	}

	h.setSessionCookie(w, session.Token)
	http.Redirect(w, r, safeNext(next), http.StatusSeeOther)
}

// logout clears the session and redirects to login.
func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.clearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// rootTickets shows top-level tickets (no parent).
func (h *handlers) rootTickets(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)

		return
	}

	userID := userIDFromRequest(r)

	tix, err := tickets.GetTicketsByParent(r.Context(), userID, nil)
	if err != nil {
		h.serverError(r.Context(), w, "loading tickets", err)

		return
	}

	openTix := filterOpen(tix)
	tickets.SortForDisplay(openTix, time.Now())

	childCounts, err := tickets.CountOpenChildren(r.Context(), userID, ticketIDs(openTix))
	if err != nil {
		h.serverError(r.Context(), w, "counting children", err)

		return
	}

	h.render(w, r, "ticket_list_page.html", pageData{
		Title:       "Tickets",
		ActiveNav:   "tickets",
		Tickets:     openTix,
		ChildCounts: childCounts,
	})
}

// ticketDetail shows a ticket and its children.
func (h *handlers) ticketDetail(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	ticket, err := tickets.GetTicketByID(r.Context(), userID, ticketID)
	if err != nil {
		http.NotFound(w, r)

		return
	}

	children, err := tickets.GetTicketsByParent(r.Context(), userID, &ticketID)
	if err != nil {
		h.serverError(r.Context(), w, "loading children", err)

		return
	}

	openChildren := filterOpen(children)
	tickets.SortForDisplay(openChildren, time.Now())

	ancestors, err := tickets.GetAncestors(r.Context(), userID, ticketID)
	if err != nil {
		h.serverError(r.Context(), w, "loading breadcrumbs", err)

		return
	}

	runningTime := getRunningTime(r, userID, ticketID)

	childCounts, err := tickets.CountOpenChildren(r.Context(), userID, ticketIDs(openChildren))
	if err != nil {
		h.serverError(r.Context(), w, "counting children", err)

		return
	}

	data := pageData{
		Title:       ticket.Description,
		ActiveNav:   "tickets",
		Ticket:      ticket,
		Tickets:     openChildren,
		ChildCounts: childCounts,
		Breadcrumbs: ancestors,
		RunningTime: runningTime,
	}

	if isHTMX(r) {
		h.render(w, r, "ticket_detail_swap", data)

		return
	}

	h.render(w, r, "ticket_detail_page.html", data)
}

// newTicketForm renders the create ticket form.
func (h *handlers) newTicketForm(w http.ResponseWriter, r *http.Request) {
	parentID := r.URL.Query().Get("parent_id")
	h.render(w, r, "ticket_form.html", pageData{Title: "New Ticket", ActiveNav: "tickets", ParentID: parentID})
}

// applyTicketFormValues populates ticket fields from the request form. It caps
// the request body to guard against oversized submissions and returns a
// validation error for malformed recurrence input.
func applyTicketFormValues(w http.ResponseWriter, r *http.Request, ticket *tickets.Ticket, loc *time.Location) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	ticket.Description = r.FormValue("description")
	ticket.Notes = r.FormValue("notes")
	ticket.StartTime = parseFormDateTime(r.FormValue("start_time"), loc)
	ticket.DueDate = parseFormDateTime(r.FormValue("due_date"), loc)

	if priStr := r.FormValue("priority"); priStr != "" {
		var pri int64
		if _, scanErr := fmt.Sscanf(priStr, "%d", &pri); scanErr == nil {
			ticket.Priority = &pri
		}
	}

	if daysStr := r.FormValue("days_in_week"); daysStr != "" {
		var days float32
		if _, scanErr := fmt.Sscanf(daysStr, "%f", &days); scanErr == nil {
			ticket.DaysInWeek = days
		}
	}

	count, unit, recErr := parseRecurrence(r)
	if recErr != nil {
		return recErr
	}

	ticket.RecurrenceCount = count
	ticket.RecurrenceUnit = unit

	if parentStr := r.FormValue("parent_id"); parentStr != "" {
		if pid, parseErr := uuid.Parse(parentStr); parseErr == nil {
			ticket.ParentID = &pid
		}
	}

	return nil
}

// createTicket handles the ticket creation form submission.
func (h *handlers) createTicket(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)
	loc := locFromRequest(r)

	ticket := &tickets.Ticket{}
	if err := applyTicketFormValues(w, r, ticket, loc); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}

	if _, err := tickets.CreateTicket(r.Context(), userID, ticket); err != nil {
		h.serverError(r.Context(), w, "creating ticket", err)

		return
	}

	redirectTo := "/"
	if ticket.ParentID != nil {
		redirectTo = "/tickets/" + ticket.ParentID.String()
	}

	if isHTMX(r) {
		w.Header().Set("Hx-Redirect", redirectTo)

		return
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}

// editTicketForm renders the edit ticket form.
func (h *handlers) editTicketForm(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	ticket, err := tickets.GetTicketByID(r.Context(), userID, ticketID)
	if err != nil {
		http.NotFound(w, r)

		return
	}

	times, err := tickets.GetTimesByUserID(r.Context(), userID, &tickets.TimeQuery{
		TicketIDs: []uuid.UUID{ticketID},
	})
	if err != nil {
		h.serverError(r.Context(), w, "loading times", err)

		return
	}

	sort.Slice(times, func(i, j int) bool {
		return startedAtOrZero(&times[i]).After(startedAtOrZero(&times[j]))
	})

	amounts, err := tickets.GetAmountsByUserID(r.Context(), userID, &tickets.AmountQuery{
		TicketIDs: []uuid.UUID{ticketID},
	})
	if err != nil {
		h.serverError(r.Context(), w, "loading amounts", err)

		return
	}

	sort.Slice(amounts, func(i, j int) bool {
		return amountedAtOrZero(&amounts[i]).After(amountedAtOrZero(&amounts[j]))
	})

	h.render(w, r, "ticket_form.html", pageData{
		Title:     "Edit Ticket",
		ActiveNav: "tickets",
		Ticket:    ticket,
		Times:     times,
		Amounts:   amounts,
	})
}

// updateTicket handles the edit ticket form submission.
func (h *handlers) updateTicket(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	loc := locFromRequest(r)

	ticket := &tickets.Ticket{ID: ticketID}
	if applyErr := applyTicketFormValues(w, r, ticket, loc); applyErr != nil {
		http.Error(w, applyErr.Error(), http.StatusBadRequest)

		return
	}

	if r.FormValue("closed") == "true" {
		now := time.Now()
		ticket.ClosedAt = &now
	}

	if _, updErr := tickets.UpdateTicket(r.Context(), userID, ticket); updErr != nil {
		if errors.Is(updErr, tickets.ErrCannotCloseRecurring) {
			// Refusing to close a recurring ticket is a business-rule
			// rejection, not malformed input, so use 422 to match the
			// toggleClosed close control (form-parse errors above stay 400).
			http.Error(w, updErr.Error(), http.StatusUnprocessableEntity)

			return
		}

		h.serverError(r.Context(), w, "updating ticket", updErr)

		return
	}

	redirectTo := "/tickets/" + ticketID.String()

	if isHTMX(r) {
		w.Header().Set("Hx-Redirect", redirectTo)

		return
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}

// toggleClosed toggles the closed_at timestamp on a ticket.
func (h *handlers) toggleClosed(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	ticket, err := tickets.GetTicketByID(r.Context(), userID, ticketID)
	if err != nil {
		http.NotFound(w, r)

		return
	}

	if ticket.ClosedAt == nil {
		now := time.Now()
		ticket.ClosedAt = &now
	} else {
		ticket.ClosedAt = nil
	}

	updated, updErr := tickets.UpdateTicket(r.Context(), userID, ticket)
	if updErr != nil {
		if errors.Is(updErr, tickets.ErrCannotCloseRecurring) {
			// The refusal only fires on the open->closed transition, so the
			// DB still has this ticket open. Undo the optimistic in-memory
			// close and re-render the control with the reason. renderStatus
			// sets X-Inline-Feedback so the htmx:beforeSwap hook swaps this
			// fragment despite the 4xx status.
			ticket.ClosedAt = nil
			h.renderStatus(w, r, http.StatusUnprocessableEntity, "ticket_closed_control",
				pageData{Ticket: ticket, Error: updErr.Error()})

			return
		}

		h.serverError(r.Context(), w, "toggling closed", updErr)

		return
	}

	h.render(w, r, "ticket_closed_control", pageData{Ticket: updated})
}

// toggleComplete toggles the completed_at timestamp on a ticket.
func (h *handlers) toggleComplete(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	ticket, err := tickets.GetTicketByID(r.Context(), userID, ticketID)
	if err != nil {
		http.NotFound(w, r)

		return
	}

	if ticket.CompletedAt == nil {
		now := time.Now()
		ticket.CompletedAt = &now
	} else {
		ticket.CompletedAt = nil
	}

	ticket, err = tickets.UpdateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(r.Context(), w, "toggling completion", err)

		return
	}

	// The /complete endpoint is hit from two places: the list-page checkbox
	// (wants the ticket_list_item row back) and the detail-page control (wants
	// the self-contained ticket_completed_control back). Disambiguate via the
	// htmx HX-Target header, mirroring how stopTimer distinguishes contexts.
	fragment := "ticket_list_item"
	if completedControlRequest(r) {
		fragment = "ticket_completed_control"
	}

	data := pageData{Ticket: ticket}
	if fragment == "ticket_list_item" {
		childCounts, errCount := tickets.CountOpenChildren(r.Context(), userID, []uuid.UUID{ticket.ID})
		if errCount != nil {
			h.serverError(r.Context(), w, "counting children", errCount)

			return
		}

		data.ChildCount = childCounts[ticket.ID]
	}

	h.render(w, r, fragment, data)
}

// startTimer starts a new time entry for a ticket.
func (h *handlers) startTimer(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	now := time.Now()
	timeRecord := &tickets.Time{
		TicketID:  ticketID,
		StartedAt: &now,
	}

	_, err = tickets.CreateTime(r.Context(), userID, timeRecord)
	if err != nil {
		h.serverError(r.Context(), w, "starting timer", err)

		return
	}

	if isHTMX(r) {
		ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
		if ticketErr != nil {
			h.serverError(r.Context(), w, "fetching ticket after timer start", ticketErr)

			return
		}

		running := getRunningTime(r, userID, ticketID)

		h.render(w, r, "timer_controls.html", pageData{Ticket: ticket, RunningTime: running})

		return
	}

	http.Redirect(w, r, "/tickets/"+ticketID.String(), http.StatusSeeOther)
}

// stopTimer stops a running time entry.
func (h *handlers) stopTimer(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	running := getRunningTime(r, userID, ticketID)
	if running == nil {
		h.renderTimerControls(w, r, userID, ticketID, "fetching ticket")

		return
	}

	now := time.Now()
	running.EndedAt = &now

	if _, updErr := tickets.UpdateTime(r.Context(), userID, running); updErr != nil {
		h.serverError(r.Context(), w, "stopping timer", updErr)

		return
	}

	h.renderTimerControls(w, r, userID, ticketID, "fetching ticket after timer stop")
}

// renderTimerControls writes the appropriate timer response: for HTMX requests
// it renders the running-banner or timer-controls fragment; otherwise it 303s
// back to the ticket page. fetchAction names the operation for error logging.
func (h *handlers) renderTimerControls(
	w http.ResponseWriter, r *http.Request, userID, ticketID uuid.UUID, fetchAction string,
) {
	if !isHTMX(r) {
		http.Redirect(w, r, "/tickets/"+ticketID.String(), http.StatusSeeOther)

		return
	}

	if r.Header.Get("Hx-Target") == "running-banner" {
		h.render(w, r, "running_banner", pageData{})

		return
	}

	ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
	if ticketErr != nil {
		h.serverError(r.Context(), w, fetchAction, ticketErr)

		return
	}

	h.render(w, r, "timer_controls.html", pageData{Ticket: ticket})
}

// reorderTickets accepts a JSON body with an ordered list of ticket IDs
// and persists that ordering.
func (h *handlers) reorderTickets(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	var req struct {
		IDs []string `json:"ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)

		return
	}

	ids := make([]uuid.UUID, 0, len(req.IDs))
	for _, idStr := range req.IDs {
		id, err := uuid.Parse(idStr)
		if err != nil {
			http.Error(w, "invalid ticket ID", http.StatusBadRequest)

			return
		}

		ids = append(ids, id)
	}

	if err := tickets.SetTicketOrders(r.Context(), userID, ids); err != nil {
		h.serverError(r.Context(), w, "reordering tickets", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

//nolint:gocritic // hugeParam: pageData is passed by value to keep callers passing literals.
func (h *handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	h.renderStatus(w, r, http.StatusOK, name, data)
}

// renderStatus renders name at the given HTTP status. It performs all header
// mutations (CSRF cookie) BEFORE WriteHeader, then writes the template body.
// Used for non-2xx fragment responses (validation/server errors) that HTMX
// must still swap in.
//
//nolint:gocritic // hugeParam: pageData is passed by value to mirror render and keep callers passing literals.
func (h *handlers) renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data pageData) {
	if data.CSRFToken == "" {
		data.CSRFToken = h.ensureCSRFTokenForReq(w, r)
	}

	loc, ok := r.Context().Value(keys.Timezone{}).(*time.Location)
	if !ok || loc == nil {
		loc = time.UTC
	}

	isSet, _ := r.Context().Value(keys.TimezoneIsSet{}).(bool) //nolint:errcheck // comma-ok: an absent flag correctly defaults to false

	if userID, ok := r.Context().Value(keys.UserID{}).(uuid.UUID); ok {
		data.RunningTimers = loadRunningTimers(r.Context(), userID)
	}

	// Mark error fragments as swappable so the global htmx:beforeSwap hook opts
	// them in (HTMX discards non-2xx by default). Scoped to this header so it
	// only affects fragments rendered here, not every app-wide 500 (e.g.
	// serverError's bare text) that would otherwise clobber a live hx-target.
	if status >= http.StatusBadRequest {
		w.Header().Set("X-Inline-Feedback", "1")
	}

	w.WriteHeader(status)

	h.renderWithLoc(r.Context(), w, name, data, loc, isSet)
}

// renderWithLoc renders name with the supplied loc and TimezoneIsSet flag,
// bypassing the request context. Used by setTimezone to render the freshly
// updated footer (the middleware-loaded loc is stale by the time we save).
//
//nolint:gocritic // hugeParam: pageData is passed by value to mirror render and keep callers passing literals.
func (h *handlers) renderWithLoc(ctx context.Context, w http.ResponseWriter, name string, data pageData, loc *time.Location, isSet bool) {
	data.TimezoneName = loc.String()
	data.TimezoneIsSet = isSet
	data.IANAZones = timezones.IANAZones

	tmpl, err := h.tmpl.Clone()
	if err != nil {
		slog.ErrorContext(ctx, "template clone", "error", err)
		http.Error(w, "Something went wrong", http.StatusInternalServerError)

		return
	}

	tmpl = tmpl.Funcs(timezoneAwareFuncs(loc))

	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		slog.ErrorContext(ctx, "template render error", "template", name, "error", err)
	}
}

func (h *handlers) serverError(ctx context.Context, w http.ResponseWriter, action string, err error) {
	slog.ErrorContext(ctx, "server error", "action", action, "error", err)
	http.Error(w, "Something went wrong", http.StatusInternalServerError)
}

// parseFormDateTime parses a value from an HTML datetime-local input into a
// *time.Time using loc, treating empty as nil.
func parseFormDateTime(s string, loc *time.Location) *time.Time {
	if s == "" {
		return nil
	}

	t, err := time.ParseInLocation("2006-01-02T15:04", s, loc)
	if err != nil {
		return nil
	}

	return &t
}

// parseFormFloat parses a numeric form value into a float64.
// Returns (0, false) for empty input, unparseable values, Inf, or NaN;
// (n, true) otherwise.
func parseFormFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}

	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
		return 0, false
	}

	return n, true
}

// parseRecurrence reads recurrence_count and recurrence_unit from the form,
// applying the rule "empty count clears recurrence regardless of unit".
// Returns (count, unit, validationError). validationError is non-nil only
// when the user submits an unknown unit while count is set; the
// both-or-neither and needs-anchor invariants are enforced server-side.
func parseRecurrence(r *http.Request) (count *int64, unit *string, err error) { //nolint:nonamedreturns // gocritic unnamedResult
	countStr := r.FormValue("recurrence_count")
	unitStr := r.FormValue("recurrence_unit")

	if countStr == "" {
		return nil, nil, nil
	}

	var c int64
	if _, scanErr := fmt.Sscanf(countStr, "%d", &c); scanErr != nil {
		return nil, nil, fmt.Errorf("invalid recurrence_count %q", countStr) //nolint:err113 // user-facing validation error
	}

	if unitStr == "" {
		return &c, nil, nil // let validateTicket surface ErrRecurrenceIncomplete
	}

	switch unitStr {
	case "day", "week", "month", "year":
		return &c, &unitStr, nil
	default:
		return nil, nil, fmt.Errorf("invalid recurrence_unit %q", unitStr) //nolint:err113 // user-facing validation error
	}
}

func getRunningTime(r *http.Request, userID, ticketID uuid.UUID) *tickets.Time {
	query := &tickets.TimeQuery{
		UserID:    userID,
		OmitEnded: true,
	}

	times, err := tickets.GetTimesByUserID(r.Context(), userID, query)
	if err != nil {
		return nil
	}

	for i := range times {
		if times[i].TicketID == ticketID {
			return &times[i]
		}
	}

	return nil
}

// loadRunningTimers returns the user's currently running timers (no ended_at),
// sorted oldest-first by started_at so the longest-running timer appears at
// the top of the banner. Errors are logged and swallowed: a stale or missing
// banner must not 500 the underlying page.
func loadRunningTimers(ctx context.Context, userID uuid.UUID) []tickets.Time {
	// In production the pool is always set at startup; guard nil so render
	// paths (e.g. validation fragments) stay safe when no DB is wired up.
	if database.Pool == nil {
		return nil
	}

	times, err := tickets.GetTimesByUserID(ctx, userID, &tickets.TimeQuery{
		UserID:    userID,
		OmitEnded: true,
	})
	if err != nil {
		slog.WarnContext(ctx, "loading running timers", "user_id", userID, "error", err)

		return nil
	}

	sort.Slice(times, func(i, j int) bool {
		return startedAtOrZero(&times[i]).Before(startedAtOrZero(&times[j]))
	})

	return times
}

// startedAtOrZero returns t.StartedAt or the zero time if nil. Used in
// time-record sort comparators; callers choose direction. With nil treated
// as zero time, nil started_at floats to the top of an oldest-first sort
// and to the bottom of a newest-first sort.
func startedAtOrZero(t *tickets.Time) time.Time {
	if t.StartedAt == nil {
		return time.Time{}
	}

	return *t.StartedAt
}

// amountedAtOrZero returns a.AmountedAt or the zero time if nil. Used for
// sorting amount records by amounted-at (newest first), where a nil
// amounted_at sinks to the bottom.
func amountedAtOrZero(a *tickets.Amount) time.Time {
	if a.AmountedAt == nil {
		return time.Time{}
	}

	return *a.AmountedAt
}

// ticketIDs returns the IDs of the given tickets, preserving order. Used to
// batch-fetch per-ticket child counts in one query.
func ticketIDs(tix []tickets.Ticket) []uuid.UUID {
	ids := make([]uuid.UUID, len(tix))
	for i := range tix {
		ids[i] = tix[i].ID
	}

	return ids
}

func filterOpen(tix []tickets.Ticket) []tickets.Ticket {
	var open []tickets.Ticket

	for i := range tix {
		if tix[i].ClosedAt == nil {
			open = append(open, tix[i])
		}
	}

	return open
}

// createTime adds a new time record to the ticket. Defaults: started_at = now,
// ended_at = nil (running). The new row is returned as HTML for HTMX to swap in.
func (h *handlers) createTime(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	if _, getErr := tickets.GetTicketByID(r.Context(), userID, ticketID); getErr != nil {
		http.NotFound(w, r)

		return
	}

	now := time.Now()
	timeRecord := &tickets.Time{
		TicketID:  ticketID,
		StartedAt: &now,
	}

	created, err := tickets.CreateTime(r.Context(), userID, timeRecord)
	if err != nil {
		h.serverError(r.Context(), w, "creating time", err)

		return
	}

	h.render(w, r, "time_row.html", pageData{Time: created, Saved: true})
}

// updateTime saves changes to started_at and ended_at on a time record.
// Returns the updated row HTML.
func (h *handlers) updateTime(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	userID := userIDFromRequest(r)

	timeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	loc := locFromRequest(r)

	startedAt := parseFormDateTime(r.FormValue("started_at"), loc)
	endedAt := parseFormDateTime(r.FormValue("ended_at"), loc)

	if startedAt == nil {
		h.renderStatus(w, r, http.StatusUnprocessableEntity, "time_row.html", pageData{
			Time:  &tickets.Time{ID: timeID, StartedAt: startedAt, EndedAt: endedAt},
			Error: "started_at is required",
		})

		return
	}

	if endedAt != nil && !endedAt.After(*startedAt) {
		h.renderStatus(w, r, http.StatusUnprocessableEntity, "time_row.html", pageData{
			Time:  &tickets.Time{ID: timeID, StartedAt: startedAt, EndedAt: endedAt},
			Error: "ended_at must be after started_at",
		})

		return
	}

	updated, err := tickets.UpdateTime(r.Context(), userID, &tickets.Time{
		ID:        timeID,
		StartedAt: startedAt,
		EndedAt:   endedAt,
	})
	if err != nil {
		if errors.Is(err, tickets.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		slog.ErrorContext(r.Context(), "updating time", "error", err)
		h.renderStatus(w, r, http.StatusInternalServerError, "time_row.html", pageData{
			Time:  &tickets.Time{ID: timeID, StartedAt: startedAt, EndedAt: endedAt},
			Error: "Couldn't save — try again",
		})

		return
	}

	h.render(w, r, "time_row.html", pageData{Time: updated, Saved: true})
}

// deleteTime removes a time record. Responds 204; HTMX swaps the row out.
func (h *handlers) deleteTime(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	timeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	if _, err := tickets.DeleteTime(r.Context(), userID, &tickets.Time{ID: timeID}); err != nil {
		if errors.Is(err, tickets.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		h.serverError(r.Context(), w, "deleting time", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// createAmount adds a new amount record to the ticket. Defaults: amount = 0,
// amounted_at = now. Returns the new row HTML.
func (h *handlers) createAmount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	if _, getErr := tickets.GetTicketByID(r.Context(), userID, ticketID); getErr != nil {
		http.NotFound(w, r)

		return
	}

	now := time.Now()
	amount := &tickets.Amount{
		TicketID:   ticketID,
		Amount:     0,
		AmountedAt: &now,
	}

	created, err := tickets.CreateAmount(r.Context(), userID, amount)
	if err != nil {
		h.serverError(r.Context(), w, "creating amount", err)

		return
	}

	h.render(w, r, "amount_row.html", pageData{Amount: created})
}

// updateAmount saves changes to amount and amounted_at on an amount record.
// Returns the updated row HTML.
func (h *handlers) updateAmount(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	userID := userIDFromRequest(r)

	amountID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	value, ok := parseFormFloat(r.FormValue("amount"))
	if !ok {
		http.Error(w, "amount must be a number", http.StatusBadRequest)

		return
	}

	loc := locFromRequest(r)

	amountedAt := parseFormDateTime(r.FormValue("amounted_at"), loc)
	if amountedAt == nil {
		http.Error(w, "amounted_at is required", http.StatusBadRequest)

		return
	}

	updated, err := tickets.UpdateAmount(r.Context(), userID, &tickets.Amount{
		ID:         amountID,
		Amount:     value,
		AmountedAt: amountedAt,
	})
	if err != nil {
		if errors.Is(err, tickets.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		h.serverError(r.Context(), w, "updating amount", err)

		return
	}

	h.render(w, r, "amount_row.html", pageData{Amount: updated})
}

// deleteAmount removes an amount record. Responds 204; HTMX swaps the row out.
func (h *handlers) deleteAmount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	amountID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	if _, err := tickets.DeleteAmount(r.Context(), userID, &tickets.Amount{ID: amountID}); err != nil {
		if errors.Is(err, tickets.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		h.serverError(r.Context(), w, "deleting amount", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// setTimezone validates the submitted IANA name, persists it on the user, and
// re-renders the footer (HTMX) or 303s back to the referer (non-HTMX).
func (h *handlers) setTimezone(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	userID := userIDFromRequest(r)
	name := strings.TrimSpace(r.FormValue("timezone"))

	if err := timezones.Validate(name); err != nil {
		http.Error(w, "invalid timezone", http.StatusBadRequest)

		return
	}

	if err := auth.UpdateUserTimezone(r.Context(), userID, name); err != nil {
		h.serverError(r.Context(), w, "updating timezone", err)

		return
	}

	if isHTMX(r) {
		loc, lerr := time.LoadLocation(name)
		if lerr != nil {
			// Should not happen — Validate just succeeded — but be safe.
			loc = time.UTC
		}

		h.renderWithLoc(r.Context(), w, "footer", pageData{}, loc, true)

		return
	}

	redirectTo := r.Header.Get("Referer")
	if redirectTo == "" {
		redirectTo = "/"
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}

// searchPage renders the full-text search box and, when a query is present,
// the matching non-closed tickets with highlighted snippets.
func (h *handlers) searchPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	data := pageData{Title: "Search", ActiveNav: "search", Query: query}

	if query != "" {
		results, err := tickets.SearchTickets(r.Context(), userID, query, 0)
		if err != nil {
			h.serverError(r.Context(), w, "searching tickets", err)

			return
		}

		data.SearchResults = make([]searchResultView, len(results))
		for i := range results {
			data.SearchResults[i] = searchResultView{
				Ticket:       results[i].Ticket,
				DescSnippet:  highlightSnippet(results[i].DescSnippet),
				NotesSnippet: highlightSnippet(results[i].NotesSnippet),
			}
		}
	}

	h.render(w, r, "search_page.html", data)
}

// healthz is a simple liveness check for load balancers. No auth, no DB.
func (h *handlers) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	if _, err := w.Write([]byte("ok\n")); err != nil {
		slog.ErrorContext(r.Context(), "healthz write", "error", err)
	}
}
