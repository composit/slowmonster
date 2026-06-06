package oauth_test

import (
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
)

func TestScopeContains(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		granted    string
		requested  string
		wantSubset bool
	}{
		{"identical", "slowmo.read slowmo.write", "slowmo.read slowmo.write", true},
		{"narrower", "slowmo.read slowmo.write", "slowmo.read", true},
		{"broader_requested", "slowmo.read", "slowmo.read slowmo.write", false},
		{"unrelated_requested", "slowmo.read", "billing.write", false},
		{"empty_requested", "slowmo.read", "", true},
		{"empty_granted_nonempty_requested", "", "slowmo.read", false},
		{"whitespace_normalized", " slowmo.read  slowmo.write ", "slowmo.write slowmo.read", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := oauth.ScopeContains(tc.granted, tc.requested)
			if got != tc.wantSubset {
				t.Fatalf("ScopeContains(%q, %q) = %v, want %v", tc.granted, tc.requested, got, tc.wantSubset)
			}
		})
	}
}
