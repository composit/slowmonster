package recovery_test

import (
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

func TestGenerateCodeFormat(t *testing.T) {
	t.Parallel()

	for range 20 {
		code, err := recovery.GenerateCode()
		if err != nil {
			t.Fatalf("generateCode: %v", err)
		}

		if len(code) != recovery.CodeLength+2 {
			t.Fatalf("code length %d, want %d (got %q)", len(code), recovery.CodeLength+2, code)
		}

		if code[4] != '-' || code[9] != '-' {
			t.Fatalf("expected dashes at positions 4 and 9, got %q", code)
		}

		for i, r := range code {
			if i == 4 || i == 9 {
				continue
			}

			if !strings.ContainsRune(recovery.CodeAlphabet, r) {
				t.Fatalf("char %q not in alphabet (code %q)", r, code)
			}
		}
	}
}

func TestGenerateBatchUnique(t *testing.T) {
	t.Parallel()

	codes, err := recovery.GenerateBatch()
	if err != nil {
		t.Fatalf("GenerateBatch: %v", err)
	}

	if len(codes) != recovery.BatchSize {
		t.Fatalf("batch size %d, want %d", len(codes), recovery.BatchSize)
	}

	seen := make(map[string]struct{})

	for _, c := range codes {
		if _, dup := seen[c]; dup {
			t.Fatalf("duplicate code in batch: %s", c)
		}

		seen[c] = struct{}{}
	}
}

func TestNormalizeCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want string
	}{
		{"abcd-efgh-jkmn", "ABCDEFGHJKMN"},
		{"ABCD-EFGH-JKMN", "ABCDEFGHJKMN"},
		{"  ABCD EFGH JKMN  ", "ABCDEFGHJKMN"},
		{"abcd--efgh--jkmn", "ABCDEFGHJKMN"},
	}

	for _, tc := range tests {
		got := recovery.NormalizeCode(tc.in)
		if got != tc.want {
			t.Fatalf("recovery.NormalizeCode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAlphabetExcludesAmbiguous(t *testing.T) {
	t.Parallel()

	for _, ch := range "01ILO" {
		if strings.ContainsRune(recovery.CodeAlphabet, ch) {
			t.Fatalf("alphabet must exclude %q", ch)
		}
	}
}
