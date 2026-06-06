package devicecodes_test

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

func TestGenerateDeviceCode_PrefixAndHash(t *testing.T) {
	t.Parallel()

	plain, hash, err := devicecodes.GenerateDeviceCode()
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
	if !bytes.Equal(hash, want[:]) {
		t.Fatalf("hash mismatch")
	}
}

func TestGenerateUserCode_ShapeAndAlphabet(t *testing.T) {
	t.Parallel()

	for range 50 {
		code, err := devicecodes.GenerateUserCode()
		if err != nil {
			t.Fatalf("generateUserCode: %v", err)
		}

		if len(code) != devicecodes.UserCodeLength {
			t.Fatalf("len=%d want %d (%q)", len(code), devicecodes.UserCodeLength, code)
		}

		for _, r := range code {
			if !strings.ContainsRune(devicecodes.UserCodeAlphabet, r) {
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
		" abcd efgh ": "ABCDEFGH", //nolint:gocritic // mapKey: surrounding spaces are the test input being normalized
		"a-b-c-d":     "ABCD",
		"":            "",
	}

	for in, want := range cases {
		got := devicecodes.NormalizeUserCode(in)
		if got != want {
			t.Fatalf("devicecodes.NormalizeUserCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatUserCode(t *testing.T) {
	t.Parallel()

	if got := devicecodes.FormatUserCode("ABCDEFGH"); got != "ABCD-EFGH" {
		t.Fatalf("devicecodes.FormatUserCode(ABCDEFGH) = %q, want ABCD-EFGH", got)
	}

	if got := devicecodes.FormatUserCode("ABCD"); got != "ABCD" {
		t.Fatalf("devicecodes.FormatUserCode(ABCD) = %q, want ABCD", got)
	}
}
