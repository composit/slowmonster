package web

import (
	"errors"
	"net/http"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// reportsIndex renders the index of all report definitions for the user.
func (h *handlers) reportsIndex(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	defs, err := reports.List(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading reports", err)

		return
	}

	h.render(w, r, "reports_list_page.html", pageData{
		Title:     "Reports",
		ActiveNav: "reports",
		Reports:   defs,
	})
}

// reportDetail runs one report and renders its result table.
func (h *handlers) reportDetail(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		http.NotFound(w, r)

		return
	}

	def, err := reports.GetByName(r.Context(), userID, name)
	if err != nil {
		if errors.Is(err, reports.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		h.serverError(r.Context(), w, "loading report", err)

		return
	}

	executed, err := reports.RunOne(r.Context(), userID, def)
	if err != nil {
		h.serverError(r.Context(), w, "running report", err)

		return
	}

	data := pageData{
		Title:     def.Name,
		ActiveNav: "reports",
		Report:    def,
		Executed:  &executed,
	}

	if isHTMX(r) {
		h.render(w, r, "report_detail_swap", data)

		return
	}

	h.render(w, r, "report_detail_page.html", data)
}
