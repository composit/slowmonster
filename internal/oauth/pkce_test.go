package oauth

import "testing"

func TestVerifyS256_KnownVector(t *testing.T) {
	t.Parallel()

	// From RFC 7636 Appendix B.
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	challenge := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

	if !VerifyS256(verifier, challenge) {
		t.Fatalf("expected verification to succeed for RFC 7636 §B vector")
	}
}

func TestVerifyS256_Mismatch(t *testing.T) {
	t.Parallel()

	if VerifyS256("verifier-a", "challenge-for-something-else") {
		t.Fatalf("expected mismatch to fail verification")
	}
}

func TestVerifyS256_Empty(t *testing.T) {
	t.Parallel()

	if VerifyS256("", "") {
		t.Fatalf("empty inputs must not verify")
	}

	if VerifyS256("verifier", "") {
		t.Fatalf("empty challenge must not verify")
	}

	if VerifyS256("", "challenge") {
		t.Fatalf("empty verifier must not verify")
	}
}
