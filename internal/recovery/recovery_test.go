package recovery

import (
	"strings"
	"testing"
)

func TestGenerateCodeFormat(t *testing.T) {
	t.Parallel()

	for i := 0; i < 20; i++ {
		code, err := generateCode()
		if err != nil {
			t.Fatalf("generateCode: %v", err)
		}

		if len(code) != codeLength+2 {
			t.Fatalf("code length %d, want %d (got %q)", len(code), codeLength+2, code)
		}

		if code[4] != '-' || code[9] != '-' {
			t.Fatalf("expected dashes at positions 4 and 9, got %q", code)
		}

		for i, r := range code {
			if i == 4 || i == 9 {
				continue
			}

			if !strings.ContainsRune(codeAlphabet, r) {
				t.Fatalf("char %q not in alphabet (code %q)", r, code)
			}
		}
	}
}

func TestGenerateBatchUnique(t *testing.T) {
	t.Parallel()

	codes, err := GenerateBatch()
	if err != nil {
		t.Fatalf("GenerateBatch: %v", err)
	}

	if len(codes) != batchSize {
		t.Fatalf("batch size %d, want %d", len(codes), batchSize)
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
		got := normalizeCode(tc.in)
		if got != tc.want {
			t.Fatalf("normalizeCode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAlphabetExcludesAmbiguous(t *testing.T) {
	t.Parallel()

	for _, ch := range "01ILO" {
		if strings.ContainsRune(codeAlphabet, ch) {
			t.Fatalf("alphabet must exclude %q", ch)
		}
	}
}
