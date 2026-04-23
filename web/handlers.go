package web

import (
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

type handlers struct {
	tmpl           *template.Template
	publicKey      *ecdsa.PublicKey
	privateKeyFile string
}

type pageData struct {
	Title       string
	Ticket      *tickets.Ticket
	Tickets     []tickets.Ticket
	Breadcrumbs []tickets.Ticket
	ParentID    string
	RunningTime *tickets.Time
	Error       string
}

func userIDFromRequest(r *http.Request) uuid.UUID {
	return r.Context().Value(keys.UserID{}).(uuid.UUID) //nolint:forcetypeassert // guaranteed by auth middleware
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// loginPage renders the login form.
func (h *handlers) loginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "login.html", pageData{Title: "Login"})
}

// loginSubmit processes the login form.
func (h *handlers) loginSubmit(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	session, err := auth.Login(r.Context(), username, password, h.privateKeyFile)
	if err != nil {
		slog.Warn("login failed", "username", username, "error", err)
		h.render(w, "login.html", pageData{Title: "Login", Error: "Invalid username or password"})

		return
	}

	setSessionCookie(w, session.Token)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// logout clears the session and redirects to login.
func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w)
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
		h.serverError(w, "loading tickets", err)
		return
	}

	openTix := filterOpen(tix)

	h.render(w, "ticket_list_page.html", pageData{
		Title:   "Tickets",
		Tickets: openTix,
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
		h.serverError(w, "loading children", err)
		return
	}

	openChildren := filterOpen(children)

	ancestors, err := tickets.GetAncestors(r.Context(), userID, ticketID)
	if err != nil {
		h.serverError(w, "loading breadcrumbs", err)
		return
	}

	runningTime := getRunningTime(r, userID, ticketID)

	data := pageData{
		Title:       ticket.Description,
		Ticket:      ticket,
		Tickets:     openChildren,
		Breadcrumbs: ancestors,
		RunningTime: runningTime,
	}

	if isHTMX(r) {
		h.render(w, "ticket_detail_partial.html", data)
		return
	}

	h.render(w, "ticket_detail_page.html", data)
}

// newTicketForm renders the create ticket form.
func (h *handlers) newTicketForm(w http.ResponseWriter, r *http.Request) {
	parentID := r.URL.Query().Get("parent_id")
	h.render(w, "ticket_form.html", pageData{Title: "New Ticket", ParentID: parentID})
}

// createTicket handles the ticket creation form submission.
func (h *handlers) createTicket(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticket := &tickets.Ticket{
		Description: r.FormValue("description"),
		Notes:       r.FormValue("notes"),
	}

	if priStr := r.FormValue("priority"); priStr != "" {
		var pri int64
		if _, err := fmt.Sscanf(priStr, "%d", &pri); err == nil {
			ticket.Priority = &pri
		}
	}

	if daysStr := r.FormValue("days_in_week"); daysStr != "" {
		var days float32
		if _, err := fmt.Sscanf(daysStr, "%f", &days); err == nil {
			ticket.DaysInWeek = days
		}
	}

	if parentStr := r.FormValue("parent_id"); parentStr != "" {
		pid, err := uuid.Parse(parentStr)
		if err == nil {
			ticket.ParentID = &pid
		}
	}

	_, err := tickets.CreateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(w, "creating ticket", err)
		return
	}

	redirectTo := "/"
	if ticket.ParentID != nil {
		redirectTo = "/tickets/" + ticket.ParentID.String()
	}

	if isHTMX(r) {
		w.Header().Set("HX-Redirect", redirectTo)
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

	h.render(w, "ticket_form.html", pageData{Title: "Edit Ticket", Ticket: ticket})
}

// updateTicket handles the edit ticket form submission.
func (h *handlers) updateTicket(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ticket := &tickets.Ticket{
		ID:          ticketID,
		Description: r.FormValue("description"),
		Notes:       r.FormValue("notes"),
	}

	if priStr := r.FormValue("priority"); priStr != "" {
		var pri int64
		if _, err := fmt.Sscanf(priStr, "%d", &pri); err == nil {
			ticket.Priority = &pri
		}
	}

	if daysStr := r.FormValue("days_in_week"); daysStr != "" {
		var days float32
		if _, err := fmt.Sscanf(daysStr, "%f", &days); err == nil {
			ticket.DaysInWeek = days
		}
	}

	if parentStr := r.FormValue("parent_id"); parentStr != "" {
		pid, err := uuid.Parse(parentStr)
		if err == nil {
			ticket.ParentID = &pid
		}
	}

	if r.FormValue("closed") == "true" {
		now := time.Now()
		ticket.ClosedAt = &now
	}

	_, err = tickets.UpdateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(w, "updating ticket", err)
		return
	}

	redirectTo := "/tickets/" + ticketID.String()

	if isHTMX(r) {
		w.Header().Set("HX-Redirect", redirectTo)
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

	ticket, err = tickets.UpdateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(w, "toggling closed", err)
		return
	}

	h.render(w, "ticket_closed_control", pageData{Ticket: ticket})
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
		h.serverError(w, "toggling completion", err)
		return
	}

	h.render(w, "ticket_list_item", pageData{Ticket: ticket})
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
		h.serverError(w, "starting timer", err)
		return
	}

	if isHTMX(r) {
		ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
		if ticketErr != nil {
			h.serverError(w, "fetching ticket after timer start", ticketErr)
			return
		}

		running := getRunningTime(r, userID, ticketID)

		h.render(w, "timer_controls.html", pageData{Ticket: ticket, RunningTime: running})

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
		if isHTMX(r) {
			ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
			if ticketErr != nil {
				h.serverError(w, "fetching ticket", ticketErr)
				return
			}

			h.render(w, "timer_controls.html", pageData{Ticket: ticket})

			return
		}

		http.Redirect(w, r, "/tickets/"+ticketID.String(), http.StatusSeeOther)

		return
	}

	now := time.Now()
	running.EndedAt = &now

	_, err = tickets.UpdateTime(r.Context(), userID, running)
	if err != nil {
		h.serverError(w, "stopping timer", err)
		return
	}

	if isHTMX(r) {
		ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
		if ticketErr != nil {
			h.serverError(w, "fetching ticket after timer stop", ticketErr)
			return
		}

		h.render(w, "timer_controls.html", pageData{Ticket: ticket})

		return
	}

	http.Redirect(w, r, "/tickets/"+ticketID.String(), http.StatusSeeOther)
}

// currentTimers shows all running timers.
func (h *handlers) currentTimers(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	query := &tickets.TimeQuery{
		UserID:    userID,
		OmitEnded: true,
	}

	times, err := tickets.GetTimesByUserID(r.Context(), userID, query)
	if err != nil {
		h.serverError(w, "loading current timers", err)
		return
	}

	_ = times // TODO: render current timers template
	h.render(w, "current_timers.html", pageData{Title: "Running Timers"})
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
		h.serverError(w, "reordering tickets", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) render(w http.ResponseWriter, name string, data pageData) {
	if err := h.tmpl.ExecuteTemplate(w, name, data); err != nil {
		slog.Error("template render error", "template", name, "error", err)
	}
}

func (h *handlers) serverError(w http.ResponseWriter, action string, err error) {
	slog.Error("server error", "action", action, "error", err)
	http.Error(w, "Something went wrong", http.StatusInternalServerError)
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

func filterOpen(tix []tickets.Ticket) []tickets.Ticket {
	var open []tickets.Ticket

	for _, t := range tix {
		if t.ClosedAt == nil {
			open = append(open, t)
		}
	}

	return open
}
