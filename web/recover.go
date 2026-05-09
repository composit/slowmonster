package web

import (
	"net/http"
)

func (h *handlers) recoverPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "recover.html", pageData{Title: "Recover account"})
}
