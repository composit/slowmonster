package recovery

// Test hooks exposing unexported identifiers to the external test package.

func GenerateCode() (string, error) { return generateCode() }

func NormalizeCode(s string) string { return normalizeCode(s) }

// Unexported tuning constants exposed for tests.
const (
	CodeLength   = codeLength
	CodeAlphabet = codeAlphabet
	BatchSize    = batchSize
)
