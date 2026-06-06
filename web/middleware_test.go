package web

import (
	"net/http/httptest"
	"testing"
)

func TestSetSessionCookieSecureFlag(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		cookiesSecure  bool
		wantSecureFlag bool
	}{
		{"insecure cookies", false, false},
		{"secure cookies", true, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := &handlers{cookiesSecure: tc.cookiesSecure}
			w := httptest.NewRecorder()

			h.setSessionCookie(w, "fake-token")

			cookies := w.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("expected 1 cookie, got %d", len(cookies))
			}

			if got := cookies[0].Secure; got != tc.wantSecureFlag {
				t.Errorf("Secure = %v, want %v", got, tc.wantSecureFlag)
			}
		})
	}
}
