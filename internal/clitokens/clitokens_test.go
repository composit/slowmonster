package clitokens_test

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
)

func TestGenerate_PrefixAndShape(t *testing.T) {
	t.Parallel()

	tok, hash, err := clitokens.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if !strings.HasPrefix(tok, "slm_") {
		t.Fatalf("token missing slm_ prefix: %q", tok)
	}

	if strings.Contains(tok, "=") {
		t.Fatalf("token contains base32 padding: %q", tok)
	}

	if len(tok) < 40 {
		t.Fatalf("token unexpectedly short (%d): %q", len(tok), tok)
	}

	want := sha256.Sum256([]byte(tok))
	if !bytes.Equal(hash, want[:]) {
		t.Fatalf("hash mismatch")
	}
}

func TestGenerate_Unique(t *testing.T) {
	t.Parallel()

	seen := make(map[string]struct{}, 100)

	for i := range 100 {
		tok, _, err := clitokens.Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}

		if _, dup := seen[tok]; dup {
			t.Fatalf("duplicate token after %d generations: %q", i, tok)
		}

		seen[tok] = struct{}{}
	}
}

func TestGenerate_AlphabetIsLowercaseBase32(t *testing.T) {
	t.Parallel()

	tok, _, err := clitokens.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	body := strings.TrimPrefix(tok, "slm_")
	for _, r := range body {
		ok := (r >= 'a' && r <= 'z') || (r >= '2' && r <= '7')
		if !ok {
			t.Fatalf("token body has non base32-lower char %q in %q", r, tok)
		}
	}
}
