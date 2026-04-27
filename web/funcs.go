package web

import (
	"html/template"
	"time"
)

func templateFuncs() template.FuncMap { //nolint:funlen // template func registry
	return template.FuncMap{
		"dict": func(values ...any) map[string]any {
			if len(values)%2 != 0 {
				return nil
			}

			m := make(map[string]any, len(values)/2)

			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					continue
				}

				m[key] = values[i+1]
			}

			return m
		},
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
		"formatDateTimeInput": func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.Format("2006-01-02T15:04")
		},
		"deref": func(s *string) string {
			if s == nil {
				return ""
			}

			return *s
		},
		"shortID": func(id string) string {
			if len(id) >= 8 {
				return id[len(id)-8:]
			}

			return id
		},
		"isOpen": func(t *time.Time) bool {
			return t == nil
		},
	}
}
