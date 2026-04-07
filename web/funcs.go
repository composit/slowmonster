package web

import (
	"html/template"
	"time"
)

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"formatDate": func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.Format("Jan 2, 2006")
		},
		"formatDateTime": func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.Format("Jan 2, 2006 3:04 PM")
		},
		"formatDateInput": func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.Format("2006-01-02")
		},
		"shortID": func(id string) string {
			if len(id) >= 8 {
				return id[:8]
			}

			return id
		},
		"isOpen": func(t *time.Time) bool {
			return t == nil
		},
	}
}
