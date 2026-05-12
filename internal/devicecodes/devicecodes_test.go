package devicecodes

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestGenerateDeviceCode_PrefixAndHash(t *testing.T) {
	t.Parallel()

	plain, hash, err := generateDeviceCode()
	if err != nil {
		t.Fatalf("generateDeviceCode: %v", err)
	}

	if !strings.HasPrefix(plain, "slm_dc_") {
		t.Fatalf("missing slm_dc_ prefix: %q", plain)
	}

	if strings.Contains(plain, "=") {
		t.Fatalf("unexpected padding: %q", plain)
	}

	want := sha256.Sum256([]byte(plain))
	if string(hash) != string(want[:]) {
		t.Fatalf("hash mismatch")
	}
}

func TestGenerateUserCode_ShapeAndAlphabet(t *testing.T) {
	t.Parallel()

	for i := 0; i < 50; i++ {
		code, err := generateUserCode()
		if err != nil {
			t.Fatalf("generateUserCode: %v", err)
		}

		if len(code) != UserCodeLength {
			t.Fatalf("len=%d want %d (%q)", len(code), UserCodeLength, code)
		}

		for _, r := range code {
			if !strings.ContainsRune(userCodeAlphabet, r) {
				t.Fatalf("code has out-of-alphabet rune %q in %q", r, code)
			}
		}
	}
}

func TestNormalizeUserCode(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"abcd-efgh":   "ABCDEFGH",
		"ABCD-EFGH":   "ABCDEFGH",
		" abcd efgh ": "ABCDEFGH",
		"a-b-c-d":     "ABCD",
		"":            "",
	}

	for in, want := range cases {
		got := NormalizeUserCode(in)
		if got != want {
			t.Fatalf("NormalizeUserCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatUserCode(t *testing.T) {
	t.Parallel()

	if got := FormatUserCode("ABCDEFGH"); got != "ABCD-EFGH" {
		t.Fatalf("FormatUserCode(ABCDEFGH) = %q, want ABCD-EFGH", got)
	}

	if got := FormatUserCode("ABCD"); got != "ABCD" {
		t.Fatalf("FormatUserCode(ABCD) = %q, want ABCD", got)
	}
}
