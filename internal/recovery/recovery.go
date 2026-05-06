// Package recovery provides single-use account recovery codes.
package recovery

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

const (
	// codeAlphabet excludes 0/O, 1/I/L for unambiguous reading.
	codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ"
	codeLength   = 12 // raw alphabet chars; displayed with two dashes (length 14).
	batchSize    = 10
)

// GenerateBatch returns batchSize fresh recovery codes in display
// format (XXXX-XXXX-XXXX).
func GenerateBatch() ([]string, error) {
	out := make([]string, 0, batchSize)
	seen := make(map[string]struct{}, batchSize)

	for len(out) < batchSize {
		c, err := generateCode()
		if err != nil {
			return nil, err
		}

		if _, dup := seen[c]; dup {
			continue
		}

		seen[c] = struct{}{}
		out = append(out, c)
	}

	return out, nil
}

// generateCode returns one code in display format (XXXX-XXXX-XXXX).
func generateCode() (string, error) {
	raw := make([]byte, codeLength)

	for i := range raw {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			return "", fmt.Errorf("recovery: rand: %w", err)
		}

		raw[i] = codeAlphabet[n.Int64()]
	}

	return fmt.Sprintf("%s-%s-%s", raw[0:4], raw[4:8], raw[8:12]), nil
}

// normalizeCode returns the canonical form for hashing/comparison:
// uppercased, all whitespace and dashes stripped.
func normalizeCode(s string) string {
	s = strings.ToUpper(s)

	var b strings.Builder

	b.Grow(len(s))

	for _, r := range s {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' {
			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}
